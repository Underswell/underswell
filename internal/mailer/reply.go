package mailer

import (
	"bufio"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What a server may say: a line of 2 KiB with its ending, a reply of 64 lines, a conversation of 256 KiB.
const (
	maxLine  = 2 << 10
	maxLines = 64
	maxTalk  = 256 << 10
)

var errReply = errors.New("a reply that cannot be read")

// reply is one whole answer of the server: its code and the text of each line.
type reply struct {
	code int
	text []string
}

// answered is a whole reply with another code than the one hoped for.
type answered struct{ code int }

func (a *answered) Error() string { return "the server answered " + strconv.Itoa(a.code) }

// talk is one conversation: we say a line and read one reply, never more ahead.
type talk struct {
	conn net.Conn
	r    *bufio.Reader
	left int // bytes the server may still say
	// secured says that the conversation is under TLS
	secured bool
	gone    bool // it said that it is shutting down: nothing more is asked of it
}

// over goes on over conn, the same connection now secured; nothing read before is kept.
func (t *talk) over(conn net.Conn) { t.conn, t.r = conn, bufio.NewReaderSize(conn, maxLine) }

// read reads one reply. Every line ends in CR LF and holds the same code; the last has a space or nothing after it.
// We never ask two things at once, so anything that came with it contradicts it.
func (t *talk) read() (reply, error) {
	var got reply
	for {
		line, err := t.r.ReadSlice('\n')
		t.left -= len(line)
		switch {
		case errors.Is(err, bufio.ErrBufferFull) || t.left < 0:
			return reply{}, errReply
		case errors.Is(err, io.EOF) && len(line) > 0:
			return reply{}, io.ErrUnexpectedEOF
		case err != nil:
			return reply{}, err
		}
		s, whole := strings.CutSuffix(string(line), "\r\n")
		if !whole || len(s) < 3 || len(got.text) == maxLines {
			return reply{}, errReply
		}
		code, err := strconv.Atoi(s[:3])
		// a code is 2 to 5, then 0 to 5, then a digit (RFC 5321 4.2), and no control byte but a tab comes in the text
		if s[0] < '2' || s[0] > '5' || s[1] < '0' || s[1] > '5' || strings.ContainsFunc(s, control) {
			return reply{}, errReply
		}
		mark, text := byte(' '), ""
		if len(s) > 3 {
			mark, text = s[3], s[4:]
		}
		if err != nil || got.text != nil && code != got.code || mark != ' ' && mark != '-' {
			return reply{}, errReply
		}
		got.code, got.text = code, append(got.text, text)
		if mark == ' ' {
			if n := t.r.Buffered(); n > 0 {
				// the one thing a server may add unasked is that it is shutting down (RFC 5321 3.8)
				rest, _ := t.r.Peek(n)
				if !shutdown(string(rest)) {
					return reply{}, errReply
				}
				_, _ = t.r.Discard(n)
				t.gone = true
			}
			return got, nil
		}
		// a reply that could only go on past its bounds is not waited for
		if len(got.text) == maxLines || t.left <= 0 {
			return reply{}, errReply
		}
	}
}

// shutdown says that s is whole lines of a 421 reply.
func shutdown(s string) bool {
	body, whole := strings.CutSuffix(s, "\r\n")
	for _, line := range strings.Split(body, "\r\n") {
		whole = whole && (line == "421" || strings.HasPrefix(line, "421 ") || strings.HasPrefix(line, "421-")) &&
			!strings.ContainsFunc(line, control)
	}
	return whole
}

// plain says that every byte of the texts is one that reply text is made of: printable ASCII or a tab (RFC 5321 4.2).
func plain(texts []string) bool {
	for _, s := range texts {
		for i := range len(s) {
			if s[i] != '\t' && (s[i] < ' ' || s[i] > '~') {
				return false
			}
		}
	}
	return true
}

func control(r rune) bool { return r < ' ' && r != '\t' || r == 0x7f }

// pending is how long quiet listens for what nobody asked for.
const pending = 20 * time.Millisecond

// quiet says that the server has said nothing beyond its last reply: nothing that the secured connection has already
// taken from the wire and nothing that arrives in a short while. An answer still on its way cannot be told from a
// later one. end is the conversation's deadline, which is put back.
func (t *talk) quiet(end time.Time) bool {
	short := time.Now().Add(pending)
	if !end.IsZero() && end.Before(short) {
		short = end
	}
	if t.conn.SetReadDeadline(short) != nil {
		return false
	}
	_, err := t.r.Peek(1)
	var timeout net.Error
	return t.conn.SetReadDeadline(end) == nil && errors.As(err, &timeout) && timeout.Timeout()
}

// ask says line, nothing when empty, and reads the reply.
func (t *talk) ask(line string) (reply, error) {
	if line != "" {
		if t.gone {
			return reply{}, &answered{421}
		}
		if _, err := t.conn.Write([]byte(line + "\r\n")); err != nil {
			return reply{}, err
		}
	}
	return t.read()
}

// expect is ask for a reply whose code is one of codes (else *answered).
func (t *talk) expect(line string, codes ...int) (reply, error) {
	got, err := t.ask(line)
	if err == nil && !slices.Contains(codes, got.code) {
		err = &answered{got.code}
	}
	return got, err
}

// positive is ask for an ordinary step, where any code that begins with 2 is a yes (RFC 5321 4.2).
func (t *talk) positive(line string) error {
	got, err := t.ask(line)
	if err == nil && got.code/100 != 2 {
		err = &answered{got.code}
	}
	return err
}
