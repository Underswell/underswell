// Package mailer sends one mail (users design v3, section 7). It tells how it ended with a step of our own list and
// at most the server's number: never the server's text, and nothing of the message, the secret or the dialogue goes
// into an error or a log.
package mailer

import "context"

// End is how a mail ends.
type End string

const (
	Accepted End = "accepted" // the server took it: never "delivered"
	Refused  End = "refused"  // it or we said no before it was taken
	Unknown  End = "unknown"  // the text was handed over and no answer came
	NotSent  End = "not_sent" // never begun
)

// Step is where it failed, from our list.
type Step string

const (
	NameNotFound     Step = "name_not_found"
	NoAnswer         Step = "no_answer"
	Certificate      Step = "certificate"
	SignIn           Step = "sign_in"
	Token            Step = "token"
	SenderRefused    Step = "sender_refused"
	RecipientRefused Step = "recipient_refused"
	Other            Step = "other"
)

// Outcome is the end of a mail; Step is empty when accepted or not sent, Code is 0 when no number came.
type Outcome struct {
	End  End
	Step Step
	Code int
}

// Message is one plain text mail. From and To are each one bare address.
type Message struct {
	From, To, Subject, Text string
}

// Sender sends a mail.
type Sender interface {
	Send(ctx context.Context, m Message) Outcome
}
