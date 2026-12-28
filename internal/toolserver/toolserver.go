// Package toolserver is the sandbox side of the MCP bridge ("Socket and MCP bridge"): a JSON-RPC
// server on a unix socket that answers only the peer the kernel reports as UID 10001 in GID 10100
// (the identity container). The file mode of the socket is a first barrier; the SO_PEERCRED check
// here is the authorization.
//
// Promoted from spike/uwspike with its tests. The inventory is the closed one of
// internal/bridgetools (the agent's worktree tools); a server with no ToolSet serves an empty
// inventory. A product's tools never join it: the engine runs them (42f).
//
// At most one authorized connection is live at a time ("one connection per attempt"): a second one
// is closed without an answer. Requests over 64 KiB close the connection, and a result over 256 KiB
// is replaced by an error.
package toolserver

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"

	"underswell/internal/bridgetools"
)

// Cred is the credential of the process at the other end of a unix connection.
type Cred struct {
	UID, GID uint32
}

// Policy names the one peer the server answers.
type Policy struct {
	UID, GID uint32
}

// Allows reports whether the peer is exactly the policy's UID in the policy's GID.
func (p Policy) Allows(c Cred) bool { return c.UID == p.UID && c.GID == p.GID }

// SandboxPolicy is the identity container: UID 10001, group 10100.
var SandboxPolicy = Policy{UID: 10001, GID: 10100}

// PeerFunc reads the credentials of a connection's peer. PeerCred is the real one.
type PeerFunc func(net.Conn) (Cred, error)

// PeerCred returns the SO_PEERCRED credentials of the other end of a unix
// connection, as the kernel reports them to this process.
func PeerCred(c net.Conn) (Cred, error) {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return Cred{}, errors.New("not a unix connection")
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return Cred{}, err
	}
	var ucred *unix.Ucred
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		ucred, sockErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return Cred{}, err
	}
	if sockErr != nil {
		return Cred{}, sockErr
	}
	return Cred{UID: ucred.Uid, GID: ucred.Gid}, nil
}

// Listen creates the unix socket at path with mode 0660, replacing a stale file.
func Listen(path string) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o660); err != nil {
		_ = l.Close()
		return nil, err
	}
	return l, nil
}

// ToolSet runs the tools of the inventory. devtools.Tools is the real one.
type ToolSet interface {
	Call(name string, args json.RawMessage) (string, error)
}

// Server answers the peers its policy allows and nobody else.
type Server struct {
	Policy Policy
	Peer   PeerFunc
	Log    io.Writer
	Tools  ToolSet // nil: an empty inventory
	Open   bool    // the inventory of an open attempt (bridgetools.OpenInventory)

	logMu sync.Mutex
	live  atomic.Bool // an authorized connection is being served
}

func (s *Server) logf(format string, a ...any) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	fmt.Fprintf(s.Log, format+"\n", a...)
}

// Serve accepts connections until the listener fails or is closed.
func (s *Server) Serve(l net.Listener) error {
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go s.handle(c)
	}
}

// handle authorizes the peer before it reads a single byte of the connection, then
// serves it as the only live connection.
func (s *Server) handle(c net.Conn) {
	defer c.Close()
	cred, err := s.Peer(c)
	if err != nil {
		s.logf(logNoCreds+": %v", err)
		return
	}
	if !s.Policy.Allows(cred) {
		s.logf(logNotAllowed, cred.UID, cred.GID, s.Policy.UID, s.Policy.GID)
		return
	}
	if !s.live.CompareAndSwap(false, true) {
		s.logf(logSecond, cred.UID, cred.GID)
		return
	}
	defer s.live.Store(false)
	s.logf(logAccepted, cred.UID, cred.GID)
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 0, 64*1024), bridgetools.MaxRequest)
	for sc.Scan() {
		if out := s.answer(sc.Bytes()); out != nil {
			if _, err := fmt.Fprintf(c, "%s\n", out); err != nil {
				return
			}
		}
	}
	if errors.Is(sc.Err(), bufio.ErrTooLong) {
		s.logf("DENIED request over the cap of %d bytes; connection closed", bridgetools.MaxRequest)
	}
}

type request struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func encode(r response) []byte {
	r.JSONRPC = "2.0"
	b, _ := json.Marshal(r)
	return b
}

// answer returns the reply to one JSON-RPC line, or nil for a notification.
func (s *Server) answer(line []byte) []byte {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return encode(response{ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}})
	}
	if len(req.ID) == 0 {
		return nil
	}
	switch req.Method {
	case "ping":
		return encode(response{ID: req.ID, Result: map[string]any{}})
	case "tools/list":
		return encode(response{ID: req.ID, Result: map[string]any{"tools": s.inventory()}})
	case "tools/call":
		return s.call(req)
	}
	return encode(response{ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found"}})
}

// inventory is the closed inventory when there is a ToolSet to run it, and empty otherwise.
func (s *Server) inventory() []any {
	list := []any{}
	if s.Tools == nil {
		return list
	}
	for _, t := range bridgetools.InventoryFor(s.Open) {
		list = append(list, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema})
	}
	return list
}

// call runs one tool. A name outside the inventory is a protocol error and never reaches
// the ToolSet; a tool that fails, a refusal included, is an error result the model can read.
func (s *Server) call(req request) []byte {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return encode(response{ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}})
	}
	if s.Tools == nil || !bridgetools.HasFor(s.Open, p.Name) {
		return encode(response{ID: req.ID, Error: &rpcError{Code: -32602, Message: "unknown tool"}})
	}
	text, err := s.Tools.Call(p.Name, p.Arguments)
	isError := err != nil
	if isError {
		text = err.Error()
	}
	out := encode(response{ID: req.ID, Result: map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isError,
	}})
	if len(out) > bridgetools.MaxResult {
		s.logf("result over the cap of %d bytes for %s", bridgetools.MaxResult, p.Name)
		return encode(response{ID: req.ID, Error: &rpcError{Code: -32000, Message: "result over the cap"}})
	}
	return out
}

// Probe connects to the socket, sends one ping and returns the answer line. It
// fails when the server closes the connection without answering, which is how a
// refused peer looks.
func Probe(path string) (string, error) {
	c, err := net.Dial("unix", path)
	if err != nil {
		return "", err
	}
	defer c.Close()
	if _, err := io.WriteString(c, `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("no answer: %w", err)
	}
	return line[:len(line)-1], nil
}
