package authstate

import (
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// The kinds of sending a save takes (users design v3, section 7).
const (
	MailPassword = "password" // user and password on any server
	MailService  = "service"  // a service of the list, by SMTP
	MailRelay    = "relay"    // a relay that asks for nothing
	// MailMicrosoft is Microsoft 365 by a key pair made here; its secret is the pair, never typed.
	MailMicrosoft = "microsoft"
)

// MailSettings is how mail is sent, without the secret: a read says only that one is set. Revision 0 is none saved.
type MailSettings struct {
	Kind      string
	Fields    map[string]string
	From      string
	Revision  int
	SecretSet bool
	ChangedBy string
	ChangedAt time.Time
	// ChangedByName and LastTest are read for the page alone; LastTest is nil when this revision is untested.
	ChangedByName string
	LastTest      *MailTest
}

// MailTest is the last test of the saved settings: when it ended, and its outcome and short word as its act says.
type MailTest struct {
	At             time.Time
	Outcome, About string
}

// MailSealer seals and opens the mail secret bound to a name; the TOTP key's sealer is one.
type MailSealer interface {
	Seal(bound string, secret []byte) ([]byte, error)
	Open(bound string, sealed []byte) ([]byte, error)
}

// MailSave is one save. Seen is the revision the person saw. Secret nil keeps the stored one, only while the kind
// and the fields are the same.
type MailSave struct {
	Seen   int
	Kind   string
	Fields map[string]string
	From   string
	Secret []byte
	// Pair is the name of the waiting pair the person saw, "" for none: a save of Microsoft puts that one in use.
	Pair string
}

// MailView is the settings and both pairs, of one moment. Secret is that of the settings and PairSecret the waiting
// one; each is nil when there is none or it cannot be opened. Pair names the waiting one, "" when none waits.
type MailView struct {
	Settings   MailSettings
	Secret     []byte
	Pair       string
	PairSecret []byte
}

// PairName is the name of a pair: the SHA-256 of its certificate.
func PairName(certificate []byte) string {
	if block, _ := pem.Decode(certificate); block != nil {
		certificate = block.Bytes
	}
	return fmt.Sprintf("%x", sha256.Sum256(certificate))
}

// CanonicalMailFields gives Microsoft's two ids in small letters, as one id is written either way.
func CanonicalMailFields(kind string, fields map[string]string) map[string]string {
	fields = maps.Clone(fields)
	if fields == nil {
		fields = map[string]string{}
	}
	if kind == MailMicrosoft {
		for _, name := range []string{"tenant", "client_id"} {
			if guid.MatchString(fields[name]) {
				fields[name] = strings.ToLower(fields[name])
			}
		}
	}
	return fields
}

// MailSecretAsked is what is said when the stored secret does not serve the settings.
func MailSecretAsked(kind string) error {
	if kind == MailMicrosoft {
		return ErrMailPairNeeded
	}
	return ErrMailSecretNeeded
}

var (
	ErrNoMail           = errors.New("no mail settings are saved")
	ErrMailChanged      = errors.New("somebody changed the mail settings")
	ErrMailSecretNeeded = errors.New("the secret is asked again")
	ErrMailInput        = errors.New("mail settings that do not fit together")
	// ErrMailPairNeeded is ErrMailSecretNeeded of Microsoft, where nothing is typed.
	ErrMailPairNeeded = fmt.Errorf("a new key pair: %w", ErrMailSecretNeeded)
	ErrMailTooMany    = errors.New("too many test messages")
	// ErrMailSecretIsUser is a secret typed as the user name too, which is stored and shown in the open.
	ErrMailSecretIsUser = errors.New("the secret is the user name too")
)

// The closed check of what a sender can use: the store asks it before it changes anything, and the sender asks it too.

// MailAddress says that s is exactly one address in ASCII and nothing else: no name, no list, no line break.
// Other letters need a server that says it takes them, which this release does not ask for.
func MailAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	at := strings.LastIndexByte(s, '@')
	// SMTP takes 64 bytes before the @ and after it a domain of names, which the header syntax does not ask for
	return err == nil && a.Address == s && a.Name == "" && len(s) <= 254 && !strings.ContainsAny(s, "\r\n <>") &&
		at > 0 && at <= 64 && domain(s[at+1:], "") &&
		strings.IndexFunc(s, func(r rune) bool { return r > unicode.MaxASCII }) < 0
}

// SESRegions are the regions where Amazon SES has an SMTP endpoint, from
// https://docs.aws.amazon.com/general/latest/gr/ses.html as read on 2026-12-30.
var SESRegions = []string{"ap-northeast-1", "ap-northeast-2", "ap-northeast-3", "ap-south-1", "ap-southeast-1",
	"ap-southeast-2", "ca-central-1", "eu-central-1", "eu-north-1", "eu-west-1", "eu-west-2", "eu-west-3", "sa-east-1",
	"us-east-1", "us-east-2", "us-gov-east-1", "us-gov-west-1", "us-west-1", "us-west-2"}

// mailServices is the list of services: the regions one is asked for, and whether one is asked for the user.
var mailServices = map[string]struct {
	regions []string
	user    bool
}{
	"sendgrid": {}, "resend": {}, "postmark": {},
	"mailgun": {regions: []string{"us", "eu"}, user: true},
	"ses":     {regions: SESRegions, user: true},
}

// guid is how Microsoft writes a tenant's and an application's id.
var guid = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)

// label is one name of a domain: letters, digits and a hyphen inside.
var label = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// domain says whether s is names joined by points, the last not a number alone; also is what else a name may hold.
func domain(s, also string) bool {
	names := strings.Split(s, ".")
	for _, name := range names {
		if also != "" {
			name = strings.ReplaceAll(name, also, "a")
		}
		if !label.MatchString(name) {
			return false
		}
	}
	return len(s) <= 253 && strings.Trim(names[len(names)-1], "0123456789") != ""
}

// mailServer says whether s is an address or a host name; company names may hold an underscore.
func mailServer(s string) bool { return net.ParseIP(s) != nil || domain(s, "_") }

// word is a text of one line that says something.
func word(s string) bool { return s != "" && !strings.ContainsAny(s, "\x00\r\n") }

// CheckMailFields says whether the fields are those of their kind, no more and no less: server, port, security
// (starttls or tls) and user for a password, the first three for a relay, and service, region and user for a service,
// as it asks them. ErrMailInput when not.
func CheckMailFields(kind string, fields map[string]string) error {
	var names []string
	ok := false
	switch kind {
	case MailPassword, MailRelay:
		names = []string{"server", "port", "security"}
		if kind == MailPassword {
			names = append(names, "user")
		}
		port, err := strconv.ParseUint(fields["port"], 10, 16)
		security := fields["security"]
		ok = mailServer(fields["server"]) && err == nil && port != 0 && (security == "starttls" || security == "tls")
	case MailService:
		of, known := mailServices[fields["service"]]
		names = []string{"service", "region"}
		if of.user {
			names = append(names, "user")
		}
		region := fields["region"]
		ok = known && (of.regions == nil && region == "" || slices.Contains(of.regions, region))
	case MailMicrosoft:
		names = []string{"tenant", "client_id", "mailbox"}
		ok = guid.MatchString(fields["tenant"]) && guid.MatchString(fields["client_id"]) && MailAddress(fields["mailbox"])
	}
	if of := slices.Contains(names, "user"); of && !word(fields["user"]) {
		ok = false
	}
	for name := range fields {
		ok = ok && slices.Contains(names, name)
	}
	if !ok {
		return ErrMailInput
	}
	return nil
}

// CheckMailSecret says whether the secret goes with a kind and its fields: none for a relay, else one line, and
// never the user name, which is stored and shown in the open (ErrMailSecretIsUser).
func CheckMailSecret(kind string, fields map[string]string, secret []byte) error {
	switch {
	case kind == MailRelay && secret == nil:
		return nil
	// the pair is several lines; the sender reads it, and nobody types it
	case kind == MailMicrosoft && len(secret) > 0:
		return nil
	case kind == MailMicrosoft:
		return ErrMailInput
	case kind == MailRelay || !word(string(secret)):
		return ErrMailInput
	// a space that came with one of the two does not make the secret another one
	case strings.TrimSpace(string(secret)) == strings.TrimSpace(fields["user"]):
		return ErrMailSecretIsUser
	}
	return nil
}
