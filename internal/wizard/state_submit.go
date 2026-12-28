package wizard

import (
	"fmt"
	"io"
)

// Submit records a registration request. While one is pending it records nothing and answers that one with pending true.
func (s *State) Submit(name, folder string) (request Request, pending bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending != nil {
		return *s.pending, true, nil
	}
	id, err := newID(s.random)
	if err != nil {
		return Request{}, false, err
	}
	s.pending, s.refusal = &Request{ID: id, Name: name, Folder: folder}, ""
	return *s.pending, false, nil
}

// Pending is the pending request, if any.
func (s *State) Pending() (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		return Request{}, false
	}
	return *s.pending, true
}

// Registration is pending, refused (with its reason) or none.
func (s *State) Registration() (registration, refusal string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.pending != nil:
		return "pending", ""
	case s.refusal != "":
		return "refused", s.refusal
	}
	return "none", ""
}

func newID(random io.Reader) (string, error) {
	b := make([]byte, 16)
	if _, err := io.ReadFull(random, b); err != nil {
		return "", fmt.Errorf("read a request id: %w", err)
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}
