package pkgsource

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
)

// String names the kind, and the username of a basic credential; never the value.
func (c Credential) String() string {
	if c.Kind == "basic" {
		return "credential basic for " + c.Username
	}
	return "credential " + c.Kind
}

// GoString is String, so %#v prints no value.
func (c Credential) GoString() string { return c.String() }

// Format is String for every verb, so no verb prints the fields.
func (c Credential) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, c.String()) }

// LogValue is String, so a log line holds no value.
func (c Credential) LogValue() slog.Value { return slog.StringValue(c.String()) }

// MarshalJSON refuses: a credential never leaves as JSON.
func (c Credential) MarshalJSON() ([]byte, error) {
	return nil, errors.New("a credential is never marshalled")
}

// Wipe overwrites the value in memory.
func (c *Credential) Wipe() {
	clear(c.Secret)
	c.Secret = nil
}
