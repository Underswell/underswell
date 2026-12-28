// Package bridge is the shim that Claude Code starts as its MCP server (stdio) inside
// the identity container. It relays two methods, tools/list and tools/call, over one
// unix-socket connection to the tool server of the sandbox, and nothing else: the
// handshake (initialize, ping) it answers itself, every other method is "method not
// found", a tool outside the closed inventory of internal/bridgetools never leaves it,
// and requests over 64 KiB and results over 256 KiB are answered with an error.
//
// Promoted from spike/uwspike (the bridge reference), without its test-only tools.
package bridge

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"underswell/internal/bridgetools"
)

// Dial opens the connection to the tool server.
type Dial func() (net.Conn, error)

const (
	attempts     = 3
	redialPause  = 50 * time.Millisecond
	defaultProto = "2025-06-18"
)

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type reply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func fail(id json.RawMessage, code int, msg string) []byte {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	b, _ := json.Marshal(reply{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}})
	return b
}

func ok(id json.RawMessage, result any) []byte {
	b, _ := json.Marshal(reply{JSONRPC: "2.0", ID: id, Result: result})
	return b
}

// readLine reads one line of at most limit bytes. A longer line is read to its end and
// dropped, and tooLong is true. At end of input it returns io.EOF.
func readLine(r *bufio.Reader, limit int) (line []byte, tooLong bool, err error) {
	for {
		chunk, isPrefix, err := r.ReadLine()
		if err != nil {
			return nil, false, err
		}
		if !tooLong && len(line)+len(chunk) > limit {
			tooLong, line = true, nil
		}
		if !tooLong {
			line = append(line, chunk...)
		}
		if !isPrefix {
			return line, tooLong, nil
		}
	}
}

// upstream is the one persistent connection to the tool server.
type upstream struct {
	dial Dial
	conn net.Conn
	r    *bufio.Reader
}

func (u *upstream) drop() {
	if u.conn != nil {
		_ = u.conn.Close()
	}
	u.conn, u.r = nil, nil
}

// roundTrip sends one request line and returns the answer line. It keeps one connection
// and redials, up to three attempts, when the connection is gone. A commit whose request
// was already written is never sent a second time.
func (u *upstream) roundTrip(line []byte, once bool) ([]byte, error) {
	var last error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			time.Sleep(redialPause)
		}
		if u.conn == nil {
			c, err := u.dial()
			if err != nil {
				last = fmt.Errorf("upstream unreachable: %w", err)
				continue
			}
			u.conn, u.r = c, bufio.NewReaderSize(c, 64*1024)
		}
		if n, err := u.conn.Write(append(bytes.Clone(line), '\n')); err != nil {
			u.drop()
			last = fmt.Errorf("upstream write: %w", err)
			if once && n > 0 {
				return nil, last
			}
			continue
		}
		answer, tooLong, err := readLine(u.r, bridgetools.MaxResult)
		if tooLong {
			u.drop()
			return nil, errTooLong
		}
		if err != nil {
			u.drop()
			last = fmt.Errorf("upstream read: %w", err)
			if once {
				return nil, last
			}
			continue
		}
		return answer, nil
	}
	return nil, last
}

var errTooLong = errors.New("result over the cap")

// Run serves the MCP handshake and the two relayed methods on in and out until in ends.
func Run(in io.Reader, out io.Writer, dial Dial) error { return RunFor(in, out, dial, false) }

// RunFor is Run with the inventory of a closed or an open attempt.
func RunFor(in io.Reader, out io.Writer, dial Dial, openTools bool) error {
	up := &upstream{dial: dial}
	defer up.drop()
	r := bufio.NewReaderSize(in, 64*1024)
	write := func(b []byte) error {
		_, err := out.Write(append(b, '\n'))
		return err
	}
	for {
		line, tooLong, err := readLine(r, bridgetools.MaxRequest)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var answer []byte
		if tooLong {
			answer = fail(nil, -32600, fmt.Sprintf("request over the cap of %d bytes", bridgetools.MaxRequest))
		} else {
			answer = handle(up, line, openTools)
		}
		if answer != nil {
			if err := write(answer); err != nil {
				return err
			}
		}
	}
}

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func handle(up *upstream, line []byte, openTools bool) []byte {
	var req request
	if json.Unmarshal(line, &req) != nil || len(req.ID) == 0 {
		return nil // not JSON, or a notification: nothing to answer
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = defaultProto
		}
		return ok(req.ID, map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": bridgetools.ServerName, "version": "1"},
		})
	case "ping":
		return ok(req.ID, map[string]any{})
	case "tools/list":
		return relayList(up, req, line, openTools)
	case "tools/call":
		return relayCall(up, req, line, openTools)
	}
	return fail(req.ID, -32601, "method not found")
}

func relayCall(up *upstream, req request, line []byte, openTools bool) []byte {
	var p struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(req.Params, &p) != nil || !bridgetools.HasFor(openTools, p.Name) {
		return fail(req.ID, -32602, "unknown tool")
	}
	return relay(up, req, line, p.Name == "commit" || p.Name == "run") // never sent twice
}

func relayList(up *upstream, req request, line []byte, openTools bool) []byte {
	answer := relay(up, req, line, false)
	var got struct {
		Result *struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if json.Unmarshal(answer, &got) != nil || got.Result == nil {
		return answer // an error answer, already shaped
	}
	seen := map[string]bool{}
	for _, t := range got.Result.Tools {
		if !bridgetools.HasFor(openTools, t.Name) || seen[t.Name] {
			return fail(req.ID, -32000, "the tool server's list is outside the inventory")
		}
		seen[t.Name] = true
	}
	return answer
}

func relay(up *upstream, req request, line []byte, once bool) []byte {
	answer, err := up.roundTrip(line, once)
	switch {
	case errors.Is(err, errTooLong):
		return fail(req.ID, -32000, err.Error())
	case err != nil:
		return fail(req.ID, -32000, err.Error())
	}
	return answer
}
