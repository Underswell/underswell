// Package authweb carries the auth component over HTTP: the sign-in routes, the session cookie, the
// bearer header, the Host and Origin allowlists, CSRF, and the loopback-only listener. Every route
// is registered from one table, and every entry carries an auth decision.
package authweb

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"underswell/internal/auth"
	"underswell/internal/authstate"
	"underswell/internal/did"
)

const (
	// CookieName is the one browser cookie: the session token.
	CookieName = "underswell_session"
	// CSRFHeader carries the session's CSRF token on every state-changing browser request.
	CSRFHeader = "X-USW-CSRF"
	// DefaultBodyLimit bounds a request body unless its route names another limit; a password is at
	// most 1024 bytes.
	DefaultBodyLimit = 8 << 10
	// TaskCreateBodyLimit is the one larger limit, a transport limit only. Exactly two routes take it:
	// the API's task creation and the console's new-task form. No other route takes more than
	// DefaultBodyLimit without a new owner decision.
	TaskCreateBodyLimit = 64 << 10
)

// Decision is how a route authenticates. The zero value is no decision and cannot be registered.
type Decision int

const (
	// Public needs no credential: only sign-in, the page of a link, whose key is the credential, and "I forgot".
	Public Decision = iota + 1
	// BrowserSession needs the session cookie and, on POST, the CSRF header. A bearer is refused.
	BrowserSession
	// SessionOrBearer accepts the session cookie or a bearer token: the reads, and the API's routes. A
	// POST with the session cookie needs the CSRF header, as on BrowserSession; a bearer sends no
	// Origin.
	SessionOrBearer
	// PublicAsset is the console's one public static file: a GET of one exact console path, with no
	// credential. The guard checks Host and Origin only; it reads no cookie and the handler is given
	// no principal.
	PublicAsset
	// SessionOrAnyBearer is SessionOrBearer that also accepts the PM's limited bearer (kind pm) and an
	// agent's bearer (kind agent, the same scopes). Every other route refuses them with 403 before its
	// handler.
	SessionOrAnyBearer
)

// formBody is the only body a console route takes; the auth and API routes take JSON only.
const formBody = "application/x-www-form-urlencoded"

// ConsoleHeaders are the security headers, with font-src 'self' for every console, set on every response of a console
// route, refusals included. Cache-Control is set on every response of every route.
func ConsoleHeaders() map[string]string {
	return map[string]string{
		"Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'; font-src 'self'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
		"Cache-Control":           "no-store",
	}
}

func (d Decision) String() string {
	switch d {
	case Public:
		return "public"
	case BrowserSession:
		return "browser session"
	case SessionOrBearer:
		return "session or bearer"
	case PublicAsset:
		return "public asset"
	case SessionOrAnyBearer:
		return "session or any bearer"
	}
	return fmt.Sprintf("decision(%d)", int(d))
}

// Config is the composition of the auth routes. Every field is required.
type Config struct {
	Service *auth.Service
	// AllowedHosts are the exact Host values served, e.g. "127.0.0.1:7421".
	AllowedHosts []string
	// AllowedOrigins are the exact Origin values a browser may send, e.g. "http://127.0.0.1:7421".
	AllowedOrigins []string
	// Log receives one line per request: method, path, status. Never a credential.
	Log *slog.Logger
	// Routes are added to the auth routes in the same table, behind the same guard (the API). Each
	// carries its own auth decision.
	Routes []Route
	// SignInPage is the path a console request whose authentication is refused is sent to.
	// Required when a console route is added.
	SignInPage string
	// Acts stores who did what for the routes that have an act.
	Acts Acts
	// Mail is how mail is sent and set up; without it the routes of the mail answer that there is none.
	Mail Mail
	// Project is the name of the installation's project, or empty when it has none: an invitation's page says it.
	Project string
}

type handler struct {
	svc        *auth.Service
	hosts      []string
	origins    []string
	log        *slog.Logger
	signInPage string
	acts       Acts
	mail       Mail
	project    string
}

// Route is one entry of the route table.
type Route struct {
	Method, Path string
	Auth         Decision
	// Console marks a route of the console: a POST takes a form body only, every response carries
	// ConsoleHeaders, and a refused authentication sends the browser to the sign-in page.
	Console bool
	// Mount marks a PublicAsset GET of a directory path (ending in "/"), served for every path under
	// it as sent; every answer carries ConsoleHeaders.
	Mount bool
	// Handle serves a request the guard let through, with the principal it authenticated (the
	// zero Principal on a Public route).
	Handle func(http.ResponseWriter, *http.Request, auth.Principal)
	// BodyLimit is the most bytes the guard lets the route's handler read from a POST body. Zero is
	// DefaultBodyLimit; only TaskCreateBodyLimit is larger.
	BodyLimit int64
	// Act is the act of the closed list that a POST of a signed-in person is: the guard writes its line and the
	// result the handler says with Ended.
	Act did.Act
	// ByWork marks a POST whose line, if any, the part that does the work writes with its own change.
	ByWork bool
	// NotAct marks a POST that changes nothing anybody did: no line.
	NotAct bool
}

// Limit is the route's body limit: its BodyLimit, or DefaultBodyLimit when it names none.
func (r Route) Limit() int64 {
	if r.BodyLimit == 0 {
		return DefaultBodyLimit
	}
	return r.BodyLimit
}

// routeTable is every route the auth component serves. h may be nil when only the table is read.
func routeTable(h *handler) []Route {
	return slices.Concat([]Route{
		{Method: http.MethodPost, Path: "/auth/sign-in", Auth: Public, ByWork: true, Handle: h.signIn},
		{Method: http.MethodPost, Path: "/auth/sign-in/code", Auth: Public, ByWork: true, Handle: h.signInCode},
		{Method: http.MethodPost, Path: "/auth/sign-out", Auth: BrowserSession, Act: did.SignedOut, Handle: h.signOut},
		{Method: http.MethodPost, Path: "/auth/activity", Auth: BrowserSession, NotAct: true, Handle: h.activity},
		{Method: http.MethodGet, Path: "/auth/session", Auth: SessionOrBearer, Handle: h.session},
		{Method: http.MethodPost, Path: "/auth/tokens", Auth: BrowserSession, Act: did.TokenMade, Handle: h.mint},
		{Method: http.MethodPost, Path: "/auth/tokens/{id}/revoke", Auth: BrowserSession, Act: did.TokenRevoked, Handle: h.revoke},
	}, peopleRoutes(h), invitationRoutes(h), linkRoutes(h), forgotRoutes(h), profileRoutes(h), mailRoutes(h))
}

// NewHandler builds the auth routes. A missing port or an empty allowlist is refused.
func NewHandler(c Config) (http.Handler, error) {
	switch {
	case c.Service == nil:
		return nil, errors.New("authweb: nil auth service")
	case c.Log == nil:
		return nil, errors.New("authweb: nil log")
	case c.Acts == nil:
		return nil, errors.New("authweb: nil acts store")
	case len(c.AllowedHosts) == 0:
		return nil, errors.New("authweb: no allowed host")
	case len(c.AllowedOrigins) == 0:
		return nil, errors.New("authweb: no allowed origin")
	}
	if c.SignInPage == "" && slices.ContainsFunc(c.Routes, func(r Route) bool { return r.Console }) {
		return nil, errors.New("authweb: a console route needs a sign-in page")
	}
	h := &handler{svc: c.Service, hosts: slices.Clone(c.AllowedHosts), origins: slices.Clone(c.AllowedOrigins), log: c.Log, signInPage: c.SignInPage, acts: c.Acts, mail: c.Mail, project: c.Project}
	return newMux(h, append(routeTable(h), c.Routes...))
}

// Table is the whole route table: the auth routes followed by the added ones. It is what the
// route-table tests read; nothing is served from it.
func Table(added []Route) []Route { return append(routeTable(nil), added...) }

// newMux registers the routes, refusing one without a known auth decision.
func newMux(h *handler, routes []Route) (http.Handler, error) {
	mux := http.NewServeMux()
	seen := map[string]bool{}
	mounts := map[string]http.Handler{}
	for _, r := range routes {
		switch r.Auth {
		case Public, BrowserSession, SessionOrBearer, SessionOrAnyBearer:
			if r.Mount {
				return nil, fmt.Errorf("authweb: mount %s %s must be a public asset", r.Method, r.Path)
			}
		case PublicAsset:
			if err := checkAsset(r); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("authweb: route %s %s has no auth decision", r.Method, r.Path)
		}
		pattern := r.Method + " " + r.Path
		switch {
		case r.Handle == nil:
			return nil, fmt.Errorf("authweb: route %s has no handler", pattern)
		case seen[pattern]:
			return nil, fmt.Errorf("authweb: route %s is registered twice", pattern)
		case r.Method == http.MethodPost && r.Act == "" && !r.ByWork && !r.NotAct:
			return nil, fmt.Errorf("authweb: route %s says neither its act nor why it has none", pattern)
		}
		seen[pattern] = true
		if r.Mount {
			mounts[r.Path] = h.guard(r)
			continue
		}
		mux.Handle(pattern, h.guard(r))
	}
	var top http.Handler = mux
	if len(mounts) > 0 {
		top = mounted(mux, mounts)
	}
	if h == nil {
		return top, nil
	}
	return h.logged(top), nil
}

// mounted gives a request under a mount to the mount, with its path as sent, and any other to the mux.
func mounted(mux http.Handler, mounts map[string]http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for path, m := range mounts {
			if r.URL.Path == strings.TrimSuffix(path, "/") || strings.HasPrefix(r.URL.Path, path) {
				m.ServeHTTP(w, r)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// checkAsset admits a public asset route only as a GET of one exact console path: no wildcard, no
// directory; or as a mount of one directory, not a console route.
func checkAsset(r Route) error {
	one := r.Console && !r.Mount && !strings.HasSuffix(r.Path, "/")
	mount := r.Mount && !r.Console && len(r.Path) > 1 && strings.HasSuffix(r.Path, "/")
	if r.Method != http.MethodGet || strings.ContainsAny(r.Path, "{}") || !(one || mount) {
		return fmt.Errorf("authweb: public asset %s %s must be a GET of one exact console path", r.Method, r.Path)
	}
	return nil
}

type statusWriter struct {
	http.ResponseWriter
	status             int
	via, kind, tokenID string // set by the guard once a principal is authenticated
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// FlushError flushes the wrapped writer and returns its error, so a streaming route (the export)
// reaches its client. It is the only control the wrapper passes on: there is no Unwrap, so no
// handler behind it gets the connection's hijack or deadline controls.
func (w *statusWriter) FlushError() error {
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// logged logs method, path and status of every request and, once the guard has authenticated it,
// via and, for a bearer, its kind and token id. Nothing from headers, query or body; never a
// secret.
func (h *handler) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		args := []any{"method", r.Method, "path", r.URL.Path, "status", sw.status}
		if sw.via != "" {
			args = append(args, "via", sw.via)
		}
		if sw.via == auth.ViaBearer {
			args = append(args, "kind", sw.kind, "token_id", sw.tokenID)
		}
		h.log.Info("auth request", args...)
	})
}

// guard checks, in order: Host, Origin, the body's type (JSON, or a form on a console route),
// credentials, CSRF (every POST made with a session). A public asset is served after Origin,
// before any cookie is read. A refusal writes nothing.
func (h *handler) guard(route Route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if route.Console || route.Mount {
			for k, v := range ConsoleHeaders() {
				w.Header().Set(k, v)
			}
		}
		if !slices.Contains(h.hosts, r.Host) {
			refuse(w, http.StatusForbidden, "host not allowed")
			return
		}
		origin, hasOrigin := r.Header["Origin"]
		bearer, hasBearer := bearerToken(r)
		if hasOrigin && (len(origin) != 1 || !slices.Contains(h.origins, origin[0])) {
			refuse(w, http.StatusForbidden, "origin not allowed")
			return
		}
		if route.Auth == PublicAsset {
			route.Handle(w, r, auth.Principal{})
			return
		}
		if hasBearer && hasOrigin {
			refuse(w, http.StatusForbidden, "a bearer token is not accepted from a browser")
			return
		}
		post := r.Method == http.MethodPost
		if post && !hasBearer && !hasOrigin {
			refuse(w, http.StatusForbidden, "origin required")
			return
		}
		if post {
			want, refusal := "application/json", "a JSON body is required"
			if route.Console {
				want, refusal = formBody, "a form body is required"
			}
			if ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || ct != want {
				refuse(w, http.StatusUnsupportedMediaType, refusal)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, route.Limit())
		}
		cookies := r.CookiesNamed(CookieName)
		if len(cookies) > 1 {
			refuse(w, http.StatusBadRequest, "more than one session cookie")
			return
		}
		if route.Auth == Public {
			route.Handle(w, r, auth.Principal{})
			return
		}
		var p auth.Principal
		var err error
		switch {
		case hasBearer && len(cookies) == 1:
			refuse(w, http.StatusBadRequest, "send a session or a bearer token, not both")
			return
		case hasBearer && (route.Auth == SessionOrBearer || route.Auth == SessionOrAnyBearer):
			p, err = h.svc.Bearer(r.Context(), bearer)
		case hasBearer, len(cookies) == 0:
			err = auth.ErrUnauthenticated
		default:
			p, err = h.svc.Session(r.Context(), cookies[0].Value)
		}
		if err != nil && route.Console && errors.Is(err, auth.ErrUnauthenticated) {
			h.toSignIn(w, r)
			return
		}
		if errors.Is(err, auth.ErrUnauthenticated) {
			h.fail(w, err)
			return
		}
		if err != nil { // the lookup failed: its error may hold a row
			h.log.Error("auth internal error", "class", authstate.ErrClass(err))
			refuse(w, http.StatusInternalServerError, "internal error")
			return
		}
		if sw, ok := w.(*statusWriter); ok {
			sw.via, sw.kind, sw.tokenID = p.Via, p.Kind, p.TokenID
		}
		if p.Via == auth.ViaBearer && p.Kind != auth.BearerKind && route.Auth != SessionOrAnyBearer {
			refuse(w, http.StatusForbidden, "this token is not accepted on this route")
			return
		}
		if post && p.Via == auth.ViaSession && !auth.CSRFMatches(p, r.Header.Get(CSRFHeader)) {
			refuse(w, http.StatusForbidden, "CSRF token missing or wrong")
			return
		}
		if post && route.Act != "" {
			h.acted(w, r, p, route)
			return
		}
		route.Handle(w, r, p)
	})
}

// toSignIn sends a browser whose console request is not authenticated to the sign-in page: a
// plain page load with a 303, an htmx request (and any POST) with 401 and HX-Redirect.
func (h *handler) toSignIn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Header.Get("HX-Request") != "true" {
		http.Redirect(w, r, h.signInPage, http.StatusSeeOther)
		return
	}
	w.Header().Set("HX-Redirect", h.signInPage)
	refuse(w, http.StatusUnauthorized, "not authenticated")
}

func bearerToken(r *http.Request) (string, bool) {
	v, ok := r.Header["Authorization"]
	if !ok {
		return "", false
	}
	if len(v) != 1 {
		return "", true
	}
	token, _ := strings.CutPrefix(v[0], "Bearer ")
	if token == v[0] {
		return "", true
	}
	return token, true
}

func refuse(w http.ResponseWriter, status int, reason string) {
	writeJSON(w, status, map[string]string{"error": reason})
}

// fail maps a service error to a response. The texts are fixed: no input is echoed. An error that the service returns
// before it writes is a refusal; any other leaves the outcome unknown.
func (h *handler) fail(w http.ResponseWriter, err error) {
	if slices.ContainsFunc([]error{auth.ErrUnauthenticated, auth.ErrNeedsSession, auth.ErrUnknownToken, authstate.ErrBearerTTL},
		func(known error) bool { return errors.Is(err, known) }) {
		Ended(w, did.Result{Outcome: did.Refused})
	}
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		refuse(w, http.StatusUnauthorized, "not authenticated")
	case errors.Is(err, auth.ErrRateLimited):
		refuse(w, http.StatusTooManyRequests, "too many sign-in attempts; wait 5 minutes")
	case errors.Is(err, auth.ErrNeedsSession):
		refuse(w, http.StatusUnauthorized, "this needs a browser session")
	case errors.Is(err, auth.ErrUnknownToken):
		refuse(w, http.StatusNotFound, "unknown token")
	case errors.Is(err, authstate.ErrBearerTTL):
		refuse(w, http.StatusBadRequest, fmt.Sprintf("ttl_seconds must be between 1 and %d", authstate.MaxBearerTTLSeconds()))
	default:
		h.log.Error("auth internal error", "error", err.Error())
		refuse(w, http.StatusInternalServerError, "internal error")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// decode reads a strict JSON body: unknown fields and trailing data are refused.
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}

// decodeObject is the one reader of the body of a people's route: one whole JSON object, not null, no unknown field,
// nothing after it, within the route's limit.
func decodeObject(r *http.Request, v any) error {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	// the decoder would put another character in the place of these, and store what nobody sent
	if !utf8.Valid(raw) || unpairedSurrogate(raw) {
		return errors.New("not UTF-8 text")
	}
	if t := bytes.TrimSpace(raw); len(t) == 0 || t[0] != '{' {
		return errors.New("not a JSON object")
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return decode(r, v)
}

// unpairedSurrogate says that a JSON text escapes half of a pair of UTF-16 surrogates without the other half. Only a
// string can hold a backslash in JSON that the decoder accepts.
func unpairedSurrogate(raw []byte) bool {
	escaped := func(at int) rune { // the code unit of the escape that starts at this byte, or -1
		if at+6 > len(raw) || raw[at] != '\\' || raw[at+1] != 'u' {
			return -1
		}
		n, err := strconv.ParseUint(string(raw[at+2:at+6]), 16, 16)
		if err != nil {
			return -1
		}
		return rune(n)
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		switch r := escaped(i); {
		case !utf16.IsSurrogate(r):
			i++ // the escaped byte: a second backslash begins nothing
		case utf16.DecodeRune(r, escaped(i+6)) == utf8.RuneError:
			return true
		default:
			i += 11
		}
	}
	return false
}

// SessionCookie is the session cookie: HttpOnly, SameSite=Strict, Secure under TLS, and Max-Age 7 days,
// so closing the browser keeps it; session_live still decides whether the session is live. The console's
// sign-in sets the same cookie.
func SessionCookie(r *http.Request, value string) *http.Cookie {
	return &http.Cookie{Name: CookieName, Value: value, Path: "/", MaxAge: 7 * 24 * 60 * 60, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil}
}

// ClearedSessionCookie removes the session cookie from the browser.
func ClearedSessionCookie(r *http.Request) *http.Cookie {
	c := SessionCookie(r, "")
	c.MaxAge = -1
	return c
}

func (h *handler) signIn(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	var body struct{ Username, Password, Code string }
	if err := decode(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {username, password, code}")
		return
	}
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		refuse(w, http.StatusBadRequest, "unknown source")
		return
	}
	s, err := h.svc.Start(r.Context(), body.Username, []byte(body.Password), body.Code, source)
	if errors.Is(err, auth.ErrUnauthenticated) {
		refuse(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if s.Challenge != "" {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "code_required", "challenge": s.Challenge, "expires_in": int64(auth.ChallengeTTL / time.Second)})
		return
	}
	signedIn(w, r, s.SignedIn)
}

// signInCode completes a sign-in challenge: a valid code is the session of signIn; a wrong one is 401
// invalid_code and the challenge stays; an unknown, ended or used challenge, or one past its last code,
// is 401 challenge_expired.
func (h *handler) signInCode(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	var body struct{ Challenge, Code string }
	if err := decode(r, &body); err != nil {
		refuse(w, http.StatusBadRequest, "body must be {challenge, code}")
		return
	}
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		refuse(w, http.StatusBadRequest, "unknown source")
		return
	}
	s, err := h.svc.CompleteChallenge(r.Context(), body.Challenge, body.Code, source)
	switch {
	case errors.Is(err, auth.ErrInvalidCode):
		refuse(w, http.StatusUnauthorized, "invalid_code")
	case errors.Is(err, auth.ErrChallengeExpired):
		refuse(w, http.StatusUnauthorized, "challenge_expired")
	case err != nil:
		h.fail(w, err)
	default:
		signedIn(w, r, s)
	}
}

// signedIn answers a sign-in that opened a session: the cookie, and the username and CSRF token.
func signedIn(w http.ResponseWriter, r *http.Request, s auth.SignedIn) {
	http.SetCookie(w, SessionCookie(r, s.Token))
	writeJSON(w, http.StatusOK, map[string]string{"username": s.Username, "csrf": s.CSRF})
}

func (h *handler) signOut(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if err := h.svc.SignOut(r.Context(), r.CookiesNamed(CookieName)[0].Value); err != nil {
		h.fail(w, err)
		return
	}
	Ended(w, did.Result{Outcome: did.Done})
	http.SetCookie(w, ClearedSessionCookie(r))
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) activity(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if err := h.svc.Activity(r.Context(), r.CookiesNamed(CookieName)[0].Value); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// session answers who is signed in. A browser session also says whether its account is the first,
// when it expires (idle and at the latest) and whether its account uses TOTP; a bearer its kind
// (console v2 S3b). Never a credential but the session's own CSRF token.
func (h *handler) session(w http.ResponseWriter, _ *http.Request, p auth.Principal) {
	body := map[string]any{"username": p.Username, "via": p.Via, "account_id": p.AccountID}
	if p.Via == auth.ViaSession {
		body["csrf"], body["first"], body["totp"] = p.CSRF, p.First, p.TOTP
		body["idle_expires_at"] = p.IdleExpires.UTC().Format(time.RFC3339Nano)
		body["absolute_expires_at"] = p.AbsoluteExpires.UTC().Format(time.RFC3339Nano)
	} else {
		body["token_id"], body["kind"] = p.TokenID, p.Kind
	}
	writeJSON(w, http.StatusOK, body)
}

func (h *handler) mint(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	var body struct {
		TTLSeconds int64 `json:"ttl_seconds"`
	}
	if err := decode(r, &body); err != nil || body.TTLSeconds > math.MaxInt64/int64(time.Second) || body.TTLSeconds < math.MinInt64/int64(time.Second) {
		Refuse(w, http.StatusBadRequest, fmt.Sprintf("body must be {ttl_seconds} with 1 to %d seconds", authstate.MaxBearerTTLSeconds()))
		return
	}
	ttl := time.Duration(body.TTLSeconds) * time.Second
	if err := authstate.ValidateBearerTTL(ttl); err != nil {
		Refuse(w, http.StatusBadRequest, fmt.Sprintf("body must be {ttl_seconds} with 1 to %d seconds", authstate.MaxBearerTTLSeconds()))
		return
	}
	issued, err := h.svc.Mint(r.Context(), p, ttl)
	if err != nil {
		h.fail(w, err)
		return
	}
	Ended(w, did.Result{Outcome: did.Done, Thing: did.Thing{Kind: did.TokenThing, ID: issued.ID}})
	writeJSON(w, http.StatusCreated, map[string]any{"id": issued.ID, "token": issued.Token, "kind": issued.Kind, "expires": issued.Expires})
}

var tokenID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func (h *handler) revoke(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	id := r.PathValue("id")
	if !tokenID.MatchString(id) {
		Refuse(w, http.StatusNotFound, "unknown token")
		return
	}
	if err := h.svc.Revoke(r.Context(), p, id); err != nil {
		h.fail(w, err)
		return
	}
	Ended(w, did.Result{Outcome: did.Done, Thing: did.Thing{Kind: did.TokenThing, ID: id}})
	w.WriteHeader(http.StatusNoContent)
}
