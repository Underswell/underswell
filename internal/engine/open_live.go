package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"io"

	"underswell/internal/bridgetools"
	"underswell/internal/opencoderun"
)

// liveLineMax bounds the part of one line of the stream that is held: a longer one is not looked at.
const liveLineMax = 4 << 20

// liveWriter hears the CLI's stream while it is read and tells each message and each command of the model as it
// comes (says false: a command).
type liveWriter struct {
	tell func(says bool, text string)
	buf  []byte
}

func (w *liveWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		liveEvent(w.buf[:i], w.tell)
		w.buf = w.buf[i+1:]
	}
	if len(w.buf) > liveLineMax {
		w.buf = nil
	}
	return len(p), nil
}

// liveStreamer is a Streamer whose reader also tells a liveWriter what passes through it.
type liveStreamer struct {
	Streamer
	tell func(says bool, text string)
}

func (s liveStreamer) Follow(ctx context.Context, container string) (io.ReadCloser, error) {
	rd, err := s.Streamer.Follow(ctx, container)
	if err != nil {
		return nil, err
	}
	return liveStream{io.TeeReader(rd, &liveWriter{tell: s.tell}), rd}, nil
}

type liveStream struct {
	io.Reader
	rd io.ReadCloser
}

func (s liveStream) Close() error { return s.rd.Close() }
func (s liveStream) End() error   { return endOf(s.rd) }

// liveEvent reads one line: codex's agent_message and run items, claude's text and tool_use blocks,
// opencode's text and tool_use parts (a tool_use line comes when the call has ended), Copilot's messages and the
// start of each of its commands.
func liveEvent(line []byte, tell func(says bool, text string)) {
	type args struct{ Command string }
	var ev struct {
		Type string
		Part struct {
			Text, Tool string
			State      struct{ Input args }
		}
		Item struct {
			Type, Text, Tool string
			Arguments        args
		}
		Data struct {
			Content, ToolName string
			Arguments         args
		}
		Message struct {
			Content []struct {
				Type, Text, Name string
				Input            args
			}
		}
	}
	// A field of another shape elsewhere in the event leaves the ones read here as they are.
	_ = json.Unmarshal(line, &ev)
	switch {
	case ev.Type == "assistant.message" && ev.Data.Content != "":
		tell(true, ev.Data.Content)
	case ev.Type == "tool.execution_start" && ev.Data.ToolName == "bridge-run" && ev.Data.Arguments.Command != "":
		tell(false, ev.Data.Arguments.Command)
	case ev.Type == "text" && ev.Part.Text != "":
		tell(true, ev.Part.Text)
	case ev.Type == "tool_use" && ev.Part.Tool == opencoderun.BridgeServer+"_run" && ev.Part.State.Input.Command != "":
		tell(false, ev.Part.State.Input.Command)
	case ev.Type == "item.completed" && ev.Item.Type == "agent_message" && ev.Item.Text != "":
		tell(true, ev.Item.Text)
	case ev.Type == "item.started" && ev.Item.Type == "mcp_tool_call" && ev.Item.Tool == "run" && ev.Item.Arguments.Command != "":
		tell(false, ev.Item.Arguments.Command)
	case ev.Type == "assistant":
		for _, c := range ev.Message.Content {
			if c.Type == "text" && c.Text != "" {
				tell(true, c.Text)
			} else if c.Type == "tool_use" && c.Name == bridgetools.ToolPrefix+"run" && c.Input.Command != "" {
				tell(false, c.Input.Command)
			}
		}
	}
}
