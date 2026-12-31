package mailer

// Signing in at Microsoft: a request signed with the pair gets a short token (Microsoft identity platform,
// certificate credentials and client credentials). The two hosts are fixed here; a redirect is never followed.

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"underswell/internal/authstate"
)

const (
	loginBase = "https://login.microsoftonline.com/"
	graphBase = "https://graph.microsoft.com/"
	// maxAnswer is the most that is read of an answer: a token is a few thousand bytes.
	maxAnswer = 64 << 10
	// assertionLife is short: the signed request is used at once. Microsoft asks 10 minutes at most.
	assertionLife = 5 * time.Minute
	// tokenMargin is taken off the life a token says, so that it is never used at its end.
	tokenMargin = time.Minute
)

// tokenCache holds the one short token, in memory only, with what it was asked for: another tenant, application,
// pair, mailbox or saved revision does not get it.
type tokenCache struct {
	mu    sync.Mutex
	of    string
	value string
	until time.Time
	// floor is the oldest revision whose token is still kept.
	floor int
}

// forget drops the token when the settings became those of revision: a request of older ones that ends later keeps
// none.
func (c *tokenCache) forget(revision int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.of, c.value, c.until = "", "", time.Time{}
	c.floor = max(c.floor, revision)
}

func (c *tokenCache) get(of string, now time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.of != of || !now.Before(c.until) {
		return ""
	}
	return c.value
}

// drop forgets the token that failed, never a later one.
func (c *tokenCache) drop(value string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.value == value {
		c.of, c.value, c.until = "", "", time.Time{}
	}
}

func (c *tokenCache) put(of, value string, until time.Time, revision int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// typed settings, revision 0, have a cache of their own that nothing forgets
	if revision < c.floor {
		return
	}
	c.of, c.value, c.until = of, value, until
}

// Graph sends by Microsoft 365, from one mailbox.
type Graph struct {
	tenant, client, mailbox string
	pair                    pair
	tokens                  *tokenCache
	// revision is that of the saved settings, 0 for settings only typed.
	revision int

	// Unset outside the package: it talks to this machine instead.
	roots *x509.CertPool
	dial  func(ctx context.Context, network, address string) (net.Conn, error)
	now   func() time.Time
	limit time.Duration
}

func graphFrom(fields map[string]string, secret []byte, tokens *tokenCache) (Graph, error) {
	if err := authstate.CheckMailFields(authstate.MailMicrosoft, fields); err != nil {
		return Graph{}, ErrSettings
	}
	p, err := parsePair(secret)
	if err != nil {
		return Graph{}, ErrSettings
	}
	return Graph{tenant: fields["tenant"], client: fields["client_id"], mailbox: fields["mailbox"], pair: p, tokens: tokens}, nil
}

func (g Graph) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

// assertion is the signed request: a token signed PS256 that names the certificate by its SHA-256.
func (g Graph) assertion(audience string) (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6], id[8] = id[6]&0x0f|0x40, id[8]&0x3f|0x80
	print := sha256.Sum256(g.pair.der)
	now := g.clock()
	part := func(v map[string]any) (string, error) {
		raw, err := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(raw), err
	}
	head, err := part(map[string]any{"alg": "PS256", "typ": "JWT", "x5t#S256": base64.RawURLEncoding.EncodeToString(print[:])})
	if err != nil {
		return "", err
	}
	body, err := part(map[string]any{"aud": audience, "iss": g.client, "sub": g.client,
		"jti": fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]),
		"nbf": now.Unix(), "iat": now.Unix(), "exp": now.Add(assertionLife).Unix()})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(head + "." + body))
	signature, err := rsa.SignPSS(rand.Reader, g.pair.key, crypto.SHA256, sum[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	if err != nil {
		return "", err
	}
	return head + "." + body + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// graphReply is one answer: its number and, when it is the one the request wants, at most maxAnswer of it; whole is
// false when it was longer, was cut or was not read.
type graphReply struct {
	status int
	body   []byte
	whole  bool
}

// sentText is the body of a request; read says that some of it was taken to be sent, and after shut none is.
type sentText struct {
	mu         sync.Mutex
	text       *strings.Reader
	read, shut bool
}

func (s *sentText) Read(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shut {
		return 0, errors.New("the request has ended")
	}
	s.read = true
	return s.text.Read(b)
}

func (s *sentText) end() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shut = true
	return s.read
}

// post sends one request, once; the answer is read only when its number is want, else it is closed. handed says that
// the text was taken to be sent, so the other side may have got it.
func (g Graph) post(ctx context.Context, address, kind, bearer, body string, want int) (r graphReply, handed bool, err error) {
	text := &sentText{text: strings.NewReader(body)}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, text)
	if err != nil {
		return graphReply{}, false, err
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("Content-Type", kind)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	// the transport does not end a connection being made when its request ends: it is ended here
	dial := g.dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	deadline, bounded := ctx.Deadline()
	if !bounded {
		deadline = time.Now().Add(sendLimit)
	}
	// a new connection for each, and no HTTP/2: nothing is ever sent a second time by itself
	transport := &http.Transport{DisableKeepAlives: true, TLSHandshakeTimeout: max(time.Until(deadline), time.Millisecond),
		DialContext: func(dctx context.Context, network, address string) (net.Conn, error) {
			dctx, cancel := context.WithDeadline(dctx, deadline)
			defer cancel()
			return dial(dctx, network, address)
		},
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: g.roots}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return graphReply{}, text.end(), err
	}
	// an answer that switches protocols is the connection itself: nothing is read of what is not wanted
	defer res.Body.Close()
	if want == 0 || res.StatusCode != want {
		return graphReply{status: res.StatusCode}, true, nil
	}
	read, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	return graphReply{status: res.StatusCode, body: read, whole: err == nil && len(read) <= maxAnswer}, true, nil
}

// unreached is how it ends when no answer came and nothing was handed over.
func unreached(err error) *Outcome {
	var name *net.DNSError
	if errors.As(err, &name) && name.IsNotFound {
		return &Outcome{End: Refused, Step: NameNotFound}
	}
	o := failed(err, NoAnswer)
	return &o
}

// token is the short token, from memory while it lives, else asked for; the outcome says why there is none.
func (g Graph) token(ctx context.Context) (string, *Outcome) {
	of := fmt.Sprintf("%q %q %q %x %d", g.tenant, g.client, g.mailbox, sha256.Sum256(g.pair.der), g.revision)
	if held := g.tokens.get(of, g.clock()); held != "" {
		return held, nil
	}
	address := loginBase + g.tenant + "/oauth2/v2.0/token"
	signed, err := g.assertion(address)
	if err != nil {
		return "", &Outcome{End: Refused, Step: Other}
	}
	form := url.Values{"client_id": {g.client}, "scope": {graphBase + ".default"}, "grant_type": {"client_credentials"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"}, "client_assertion": {signed}}
	asked := g.clock()
	r, _, err := g.post(ctx, address, "application/x-www-form-urlencoded", "", form.Encode(), http.StatusOK)
	if err != nil {
		return "", unreached(err)
	}
	switch r.status {
	case http.StatusOK:
	// wrong tenant, application or certificate
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		return "", &Outcome{End: Refused, Step: SignIn, Code: r.status}
	default:
		return "", &Outcome{End: Refused, Step: Token, Code: r.status}
	}
	var got struct {
		Type    string `json:"token_type"`
		Expires int64  `json:"expires_in"`
		Access  string `json:"access_token"`
	}
	if !r.whole || json.Unmarshal(r.body, &got) != nil || !strings.EqualFold(got.Type, "Bearer") || got.Expires <= 0 ||
		got.Access == "" || strings.IndexFunc(got.Access, func(c rune) bool { return c <= ' ' || c > '~' }) >= 0 {
		return "", &Outcome{End: Refused, Step: Token, Code: r.status}
	}
	// a life beyond a day is not believed
	life := time.Duration(min(got.Expires, 86400))*time.Second - tokenMargin
	until := asked.Add(life)
	if !g.clock().Before(until) {
		return "", &Outcome{End: Refused, Step: Token, Code: r.status}
	}
	g.tokens.put(of, got.Access, until, g.revision)
	return got.Access, nil
}
