package toolserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"syscall"
)

// The desk: the tool server's third mode, for a turn of Bosun. Under the open inventory's names it knows two calls:
// read_file of DeskFacts and write_file of DeskAnswer, once. A second write, or one that fails, ends the desk: the
// engine takes an answer only from a desk that still stands.
const (
	DeskFacts     = "/uw/facts.json"
	DeskAnswer    = "/uw/answer.json"
	DeskFactsMax  = 40 << 10
	DeskAnswerMax = 16 << 10
	deskCalls     = 8
)

// Desk is the tool set of the desk.
type Desk struct {
	facts, answer string // the files behind the two paths

	mu      sync.Mutex
	calls   int
	written bool
	end     func() // ends the desk with an error code
}

// NewDesk is the desk on its two files.
func NewDesk() *Desk {
	return &Desk{facts: DeskFacts, answer: DeskAnswer, end: func() { os.Exit(1) }}
}

// Call refuses every name and path but the two, and every call after the eighth. A second write of the answer
// ends the desk: a turn that wrote twice has no answer.
func (d *Desk) Call(name string, args json.RawMessage) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls++
	var a struct{ Path, Content string }
	bad := json.Unmarshal(args, &a) // a content of another kind does not hide the path
	write := name == "write_file" && a.Path == DeskAnswer
	if write && d.written {
		d.end()
		return "", errors.New("the answer was written twice: neither counts")
	}
	switch {
	case bad != nil:
		return "", fmt.Errorf("the arguments of %s: %w", name, bad)
	case d.calls > deskCalls:
		return "", errors.New("the desk answers no more calls in this turn")
	case write:
		return d.write(a.Content)
	case name == "read_file" && a.Path == DeskFacts:
		return d.read()
	}
	return "", fmt.Errorf("the desk only reads %s and writes %s once", DeskFacts, DeskAnswer)
}

// read is the facts, whole: a link, another kind of file or one past the cap is refused.
func (d *Desk) read() (string, error) {
	f, err := os.OpenFile(d.facts, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", errors.New("the facts are not a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, DeskFactsMax+1))
	if err == nil && len(data) > DeskFactsMax {
		err = errors.New("the facts are too large")
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// write makes the answer whole under another name first: DeskAnswer is there only after a complete write, and is
// never a link or a file that was there. A write that fails ends the desk.
func (d *Desk) write(content string) (string, error) {
	if len(content) > DeskAnswerMax {
		return "", fmt.Errorf("the answer is over %d bytes", DeskAnswerMax)
	}
	part := d.answer + ".part"
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o644)
	if err == nil {
		_, err = f.WriteString(content)
		if err = errors.Join(err, f.Close()); err == nil {
			err = os.Link(part, d.answer)
		}
	}
	if err != nil {
		d.end()
		return "", err
	}
	d.written = true
	return "the answer is written", nil
}
