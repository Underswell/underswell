package mailer

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"underswell/internal/authstate"
)

// sendLimit is the time of ONE mail, all included: name, connection, TLS and the conversation.
const sendLimit = 30 * time.Second

// SMTP sends by one server. Nothing is said in the clear but the greeting and STARTTLS: TLS with a checked
// certificate comes before any sign-in or text. With User empty it signs in as nobody (a relay).
type SMTP struct {
	Host    string
	Port    int
	TLS     bool // TLS from the start; else STARTTLS, and without it nothing is sent
	User    string
	Secret  []byte
	Headers map[string]string // the service's own, such as the one that stops click counting

	// Unset outside the package: it talks to this machine instead.
	roots *x509.CertPool
	dial  func(ctx context.Context, network, address string) (net.Conn, error)
	limit time.Duration
}

// Send implements Sender.
func (s SMTP) Send(ctx context.Context, m Message) Outcome {
	if ctx.Err() != nil {
		return Outcome{End: NotSent}
	}
	switch {
	case !authstate.MailAddress(m.From):
		return Outcome{End: Refused, Step: SenderRefused}
	case !authstate.MailAddress(m.To):
		return Outcome{End: Refused, Step: RecipientRefused}
	case strings.ContainsAny(m.Subject, "\r\n"):
		return Outcome{End: Refused, Step: Other}
	}
	text, err := compose(m, s.Headers, time.Now())
	if err != nil {
		return Outcome{End: Refused, Step: Other}
	}
	limit := s.limit
	if limit == 0 {
		limit = sendLimit
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	dial := s.dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	raw, err := dial(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		var name *net.DNSError
		switch {
		case !errors.As(err, &name), name.IsTimeout, name.IsTemporary:
			return Outcome{End: Refused, Step: NoAnswer}
		case name.IsNotFound:
			return Outcome{End: Refused, Step: NameNotFound}
		}
		return Outcome{End: Refused, Step: Other}
	}
	defer raw.Close()
	// a connection that takes no end is not talked to
	if end, ok := ctx.Deadline(); ok && raw.SetDeadline(end) != nil {
		return Outcome{End: Refused, Step: Other}
	}
	// the time ending and the server stopping both cut whatever is being waited for; raw is never assigned again
	stop := context.AfterFunc(ctx, func() {
		if raw.SetDeadline(time.Unix(1, 0)) != nil {
			_ = raw.Close()
		}
	})
	defer stop()
	return s.converse(ctx, raw, m, text)
}

// converse is the conversation, from the greeting to the end.
func (s SMTP) converse(ctx context.Context, raw net.Conn, m Message, text []byte) Outcome {
	config := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12, RootCAs: s.roots}
	c := &talk{left: maxTalk}
	c.over(raw)
	secure := func() error {
		secured := tls.Client(raw, config)
		if err := secured.HandshakeContext(ctx); err != nil {
			return err
		}
		c.over(secured)
		c.secured = true
		return nil
	}
	if s.TLS {
		if err := secure(); err != nil {
			return failed(err, Other)
		}
	}
	if _, err := c.expect("", 220); err != nil {
		return failed(err, Other)
	}
	// hello gives what the server says it can do: names in capitals, each with its words
	hello := func() (map[string][]string, error) {
		said, err := c.expect("EHLO localhost", 250)
		// an old relay that is already secured and asks for no sign-in may know HELO only
		var no *answered
		if errors.As(err, &no) && (no.code == 500 || no.code == 502) && s.User == "" && c.secured {
			_, err = c.expect("HELO localhost", 250)
			return nil, err
		}
		if err != nil {
			return nil, err
		}
		offers := map[string][]string{}
		for _, line := range said.text[1:] {
			if words := strings.Fields(strings.ToUpper(line)); len(words) > 0 {
				offers[words[0]] = words[1:]
			}
		}
		return offers, nil
	}
	offers, err := hello()
	if err != nil {
		return failed(err, Other)
	}
	if !s.TLS {
		if _, offered := offers["STARTTLS"]; !offered {
			return Outcome{End: Refused, Step: Other}
		}
		if _, err := c.expect("STARTTLS", 220); err != nil {
			return failed(err, Other)
		}
		if err := secure(); err != nil {
			return failed(err, Other)
		}
		if offers, err = hello(); err != nil {
			return failed(err, Other)
		}
	}
	if s.User != "" {
		if err := s.signIn(c, offers["AUTH"]); err != nil {
			return failed(err, SignIn)
		}
	}
	if err := c.positive("MAIL FROM:<" + m.From + ">"); err != nil {
		return failed(err, SenderRefused)
	}
	if err := c.positive("RCPT TO:<" + m.To + ">"); err != nil {
		return failed(err, RecipientRefused)
	}
	if _, err := c.expect("DATA", 354); err != nil {
		return failed(err, Other)
	}
	// an answer to the text that is there before the text is no answer to it
	end, _ := ctx.Deadline()
	if quiet := c.quiet(end); !quiet || c.gone || ctx.Err() != nil {
		// ctx is asked after the deadline is put back: that would undo the cut of a stop
		return Outcome{End: Refused, Step: Other}
	}
	// a line that begins with a point gets one more, so that only ours ends the text
	body := bytes.ReplaceAll(text, []byte("\r\n."), []byte("\r\n.."))
	if !bytes.HasSuffix(body, []byte("\r\n")) {
		body = append(body, '\r', '\n')
	}
	// without the point alone the server has nothing to take: a failure here is a sure no
	if _, err := c.conn.Write(body); err != nil {
		return Outcome{End: Refused, Step: NoAnswer}
	}
	// nor is one that came while the text was going out
	if quiet := c.quiet(end); !quiet || ctx.Err() != nil {
		return Outcome{End: Refused, Step: Other}
	}
	// from here on, no whole answer means we do not know
	if _, err := c.conn.Write([]byte(".\r\n")); err != nil {
		return Outcome{End: Unknown, Step: NoAnswer}
	}
	said, err := c.read()
	switch {
	case err != nil:
		return Outcome{End: Unknown, Step: NoAnswer}
	case !plain(said.text):
		return Outcome{End: Unknown, Step: Other, Code: said.code}
	case said.code/100 == 4 || said.code/100 == 5:
		return Outcome{End: Refused, Step: Other, Code: said.code}
	case said.code/100 != 2:
		return Outcome{End: Unknown, Step: Other, Code: said.code}
	}
	_, _ = c.expect("QUIT", 221)
	return Outcome{End: Accepted}
}

// signIn signs in by PLAIN or LOGIN, whichever is offered. It is called under TLS only.
func (s SMTP) signIn(c *talk, mechanisms []string) error {
	encode := base64.StdEncoding.EncodeToString
	// challenge reads the server's 334, whose text is base64 (RFC 4954 4)
	challenge := func(say string) (string, error) {
		said, err := c.expect(say, 334)
		if err != nil {
			return "", err
		}
		asked, err := base64.StdEncoding.DecodeString(said.text[0])
		if err != nil {
			return "", errReply
		}
		return string(asked), nil
	}
	switch {
	case slices.Contains(mechanisms, "PLAIN"):
		answer := encode([]byte("\x00" + s.User + "\x00" + string(s.Secret)))
		say := "AUTH PLAIN " + answer
		// a command line has 512 bytes with its ending: a longer answer follows the server's empty question
		if len(say)+2 > 512 {
			asked, err := challenge("AUTH PLAIN")
			if err != nil {
				return err
			}
			if asked != "" {
				return errReply
			}
			say = answer
		}
		_, err := c.expect(say, 235)
		return err
	case slices.Contains(mechanisms, "LOGIN"):
		// the two questions are answered by their order: their words differ between servers
		for _, say := range []string{"AUTH LOGIN", encode([]byte(s.User))} {
			if _, err := challenge(say); err != nil {
				return err
			}
		}
		_, err := c.expect(encode(s.Secret), 235)
		return err
	}
	return errors.New("no sign-in of ours is offered")
}

// failed is a no before the text was handed over: at, or what the failure itself says.
func failed(err error, at Step) Outcome {
	var certificate *tls.CertificateVerificationError
	var said *answered
	var network net.Error
	switch {
	case errors.As(err, &certificate):
		return Outcome{End: Refused, Step: Certificate}
	case errors.As(err, &said):
		return Outcome{End: Refused, Step: at, Code: said.code}
	case errors.As(err, &network), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return Outcome{End: Refused, Step: NoAnswer}
	}
	return Outcome{End: Refused, Step: at}
}
