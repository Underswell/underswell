package mailer

import (
	"errors"
	"strconv"

	"underswell/internal/authstate"
)

// ErrSettings is settings that make no sender.
var ErrSettings = errors.New("mail settings that make no sender")

// service is a mail service by SMTP (users design v3, section 7, choice 2a): where it is and who one signs in as.
type service struct {
	host    func(region string) string
	port    int
	tls     bool
	user    string // fixed; tokenUser: the token itself; empty: the person's own
	headers map[string]string
}

const tokenUser = "(token)"

func fixed(host string) func(string) string {
	return func(string) string { return host }
}

// The list. The headers stop click counting, which would carry the key of a link through the service's address;
// Resend and SES have none that we know.
var services = map[string]service{
	"sendgrid": {host: fixed("smtp.sendgrid.net"), port: 587, user: "apikey",
		headers: map[string]string{"X-SMTPAPI": `{"filters":{"clicktrack":{"settings":{"enable":0}}}}`}},
	"resend": {host: fixed("smtp.resend.com"), port: 465, tls: true, user: "resend"},
	"postmark": {host: fixed("smtp.postmarkapp.com"), port: 587, user: tokenUser,
		headers: map[string]string{"X-PM-TrackLinks": "None"}},
	"mailgun": {port: 587, headers: map[string]string{"X-Mailgun-Track-Clicks": "no"}, host: func(region string) string {
		return map[string]string{"us": "smtp.mailgun.org", "eu": "smtp.eu.mailgun.org"}[region]
	}},
	"ses": {port: 587, host: func(region string) string { return "email-smtp." + region + ".amazonaws.com" }},
}

// FromSettings makes the SMTP sender of saved settings, which authstate's check of fields and secret allows.
func FromSettings(kind string, fields map[string]string, secret []byte) (SMTP, error) {
	if kind != authstate.MailPassword && kind != authstate.MailRelay && kind != authstate.MailService {
		return SMTP{}, ErrSettings
	}
	if err := authstate.CheckMailFields(kind, fields); err != nil {
		return SMTP{}, ErrSettings
	}
	if err := authstate.CheckMailSecret(kind, fields, secret); errors.Is(err, authstate.ErrMailSecretIsUser) {
		return SMTP{}, err
	} else if err != nil {
		return SMTP{}, ErrSettings
	}
	if kind != authstate.MailService {
		port, _ := strconv.Atoi(fields["port"])
		return SMTP{Host: fields["server"], Port: port, TLS: fields["security"] == "tls", User: fields["user"], Secret: secret}, nil
	}
	of, known := services[fields["service"]]
	if !known {
		return SMTP{}, ErrSettings
	}
	s := SMTP{Host: of.host(fields["region"]), Port: of.port, TLS: of.tls, User: of.user, Headers: of.headers, Secret: secret}
	switch of.user {
	case "":
		s.User = fields["user"]
	case tokenUser:
		s.User = string(secret)
	}
	return s, nil
}
