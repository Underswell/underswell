package copilotrun

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// cutter passes on the program's output line by line, each as soon as it is whole, with the
// held token's text cut. After a failed write it takes and drops the rest.
type cutter struct {
	to     io.Writer
	token  []byte
	line   []byte
	failed bool
}

func (c *cutter) Write(p []byte) (int, error) {
	c.line = append(c.line, p...)
	if i := bytes.LastIndexByte(c.line, '\n'); i >= 0 {
		c.pass(c.line[:i+1])
		c.line = append([]byte(nil), c.line[i+1:]...)
	}
	return len(p), nil
}

// flush passes on the last piece, one without a line feed, on a line of its own: our last line comes after it. Of a
// program that died a piece of JSON that ends too early is left out: it was cut. A line that can never be JSON goes to
// the judge, however the program ended.
func (c *cutter) flush(died bool) {
	if len(c.line) > 0 && !(died && cutShort(c.line)) {
		c.pass(append(c.line, '\n'))
	}
	c.line = nil
}

// cutShort says whether line is JSON that only ends too early.
func cutShort(line []byte) bool {
	var v json.RawMessage
	return errors.Is(json.NewDecoder(bytes.NewReader(line)).Decode(&v), io.ErrUnexpectedEOF)
}

func (c *cutter) pass(b []byte) {
	if len(b) == 0 || c.failed {
		return
	}
	_, err := c.to.Write(bytes.ReplaceAll(b, c.token, []byte("[cut]")))
	c.failed = err != nil
}
