package prep

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"underswell/internal/proxy"
)

// Source is one enabled company package source as a preparation sees it (design 5.1 and 5.4): the definition and the
// credential value the server read from its secret file. User with Secret is a user and password pair; Secret alone
// is a token. The value reaches the recipe only as a rendered file under /tmp/uw/ and in the bundle's redaction list.
type Source struct {
	Name, Kind, URL, Mode string
	Patterns              []string
	CA                    string
	PrivateAddress        bool // the owner's exception: the host may resolve to private addresses
	IPLiteral             bool // the owner's exception: the URL's host may be an IP literal
	User, Secret          string
	Revision              int64
}

// Rendered is a recipe with the company sources rendered into its files, and the values its bundle must redact.
type Rendered struct {
	Recipe  Recipe
	Secrets []string
	Pairs   [][2]string
}

// Bundle is the rendered recipe's standard-input bundle.
func (r Rendered) Bundle() Bundle { return r.Recipe.Bundle(r.Secrets, r.Pairs) }

var sourceName = regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$")

// check refuses a source that cannot be rendered safely: a plain name, an https URL without user information, a known
// mode, a credential of at least 4 bytes on one line.
func (s Source) check() error {
	u, err := url.Parse(s.URL)
	switch {
	case !sourceName.MatchString(s.Name):
		return errors.New("prep: the source name " + strconv.Quote(s.Name) + " is not a plain name")
	case err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "":
		return errors.New("prep: the source " + s.Name + " has no plain https URL")
	case s.Mode != "mirror" && s.Mode != "additional" && s.Mode != "scoped":
		return errors.New("prep: the source " + s.Name + " has no known mode")
	case s.literal() && (!s.IPLiteral || strings.Contains(u.Hostname(), ":")):
		return errors.New("prep: the source " + s.Name + " has an IP literal host without the exception, or an IPv6 one")
	case s.Secret == "" && s.User != "", s.Secret != "" && len(s.Secret) < 4:
		return errors.New("prep: the source " + s.Name + " has a credential that cannot be hidden")
	case strings.ContainsAny(s.User+s.Secret, nl+string(rune(13))+" "+string(rune(9))):
		return errors.New("prep: the source " + s.Name + " has a credential with a space or a line break")
	}
	return nil
}

// Host is the host and port the deps proxy must allow for the source, in the proxy's one canonical form (lower case, no trailing dot).
func (s Source) Host() string {
	u, _ := url.Parse(s.URL)
	h := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if u.Port() == "" {
		return h + ":443"
	}
	return h + ":" + u.Port()
}

// literal reports whether the URL's host is an IP literal.
func (s Source) literal() bool {
	u, err := url.Parse(s.URL)
	if err != nil {
		return false
	}
	_, err = netip.ParseAddr(u.Hostname())
	return err == nil
}

// Entry is the deps proxy's allowlist line for the source (Host and its exceptions): private when the owner set
// PrivateAddress, literal when the host is an IP literal (check has refused one without IPLiteral). The proxy applies the
// exceptions to this exact host and port only.
func (s Source) Entry() string {
	return proxy.Entry{Target: s.Host(), Private: s.PrivateAddress, Literal: s.literal()}.String()
}
