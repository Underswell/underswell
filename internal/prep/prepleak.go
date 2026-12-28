package prep

import "errors"

// clean is the second redaction pass of design 5.5, run on the output of a preparation before anything stores it:
// uw-prep already hid every credential value, so output that still holds one means the first pass failed and none
// of it is kept; otherwise the user information of its URLs is hidden once more.
func (r Run) clean(o *Outcome) error {
	if len(r.Secrets) == 0 && len(r.Pairs) == 0 {
		return nil
	}
	hider, err := NewRedactor(r.Secrets, r.Pairs)
	if err != nil {
		o.Stdout, o.Stderr = "", ""
		return err
	}
	if hider.Leaks([]byte(o.Stdout)) || hider.Leaks([]byte(o.Stderr)) {
		o.Stdout, o.Stderr = "", ""
		return errors.New("prep: the output of the preparation still holds a credential value, so none of it is stored")
	}
	o.Stdout, o.Stderr = string(hider.Redact([]byte(o.Stdout))), string(hider.Redact([]byte(o.Stderr)))
	return nil
}
