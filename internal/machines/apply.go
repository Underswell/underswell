package machines

import (
	"time"

	"underswell/internal/openimage"
)

// The states of a row and the reasons beside them, as the console's page reads them.
const (
	Answers    = "answers"
	Silent     = "no-answer"
	NotChecked = "not-checked"

	ReasonSilent      = "no-answer"
	ReasonIncomplete  = "incomplete"
	ReasonLogin       = "login-failed"
	ReasonFingerprint = "other-fingerprint"
	ReasonKey         = "other-key"
	ReasonHelper      = "helper"
)

// apply writes what a visit found into the row. Earlier findings stay where nothing newer came; the host key never
// changes here, and neither does the key's fingerprint.
func (s *Service) apply(m *Machine, r openimage.Entered) {
	m.Checked = s.Now().UTC().Format(time.RFC3339)
	m.Offered, m.OfferedPrint = "", ""
	// The host comes first: a new key file is looked at only on a machine that showed the accepted fingerprint.
	if r.Outcome != openimage.OtherFingerprint && r.KeyPrint != "" && m.KeyPrint != "" && r.KeyPrint != m.KeyPrint {
		m.State, m.Reason, m.OfferedPrint = NotChecked, ReasonKey, r.KeyPrint
		return
	}
	switch r.Outcome {
	case openimage.Connected, openimage.Incomplete:
		m.State, m.Reason = Answers, ""
		if r.Outcome == openimage.Incomplete {
			m.Reason = ReasonIncomplete
		}
		if r.Whole { // what a whole list does not have is not known now
			m.Version, m.Free, m.Tools = "", "", []string{}
		}
		if r.System != "" {
			m.System = r.System
		}
		if r.Version != "" {
			m.Version = r.Version
		}
		if r.Free != "" {
			m.Free = r.Free
		}
		if r.Outcome == openimage.Connected || len(r.Tools) > 0 {
			m.Tools = append([]string{}, r.Tools...)
		}
	case openimage.NoAnswer:
		m.State, m.Reason = Silent, ReasonSilent
	case openimage.LoginFailed:
		m.State, m.Reason = NotChecked, ReasonLogin
	case openimage.OtherFingerprint:
		m.State, m.Reason, m.Offered = NotChecked, ReasonFingerprint, r.Offered
	default:
		m.State, m.Reason = NotChecked, ReasonHelper
	}
}
