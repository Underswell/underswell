package machines

import (
	"context"
	"errors"
	"slices"

	"underswell/internal/openimage"
)

func (s *Service) find(id string) (Machine, error) {
	list, err := s.Store.List()
	if err != nil {
		return Machine{}, err
	}
	i := slices.IndexFunc(list, func(m Machine) bool { return m.ID == id })
	if i < 0 {
		return Machine{}, ErrUnknown
	}
	return list[i], nil
}

// Name is the name of the machine id, "" when there is none or the list is not read.
func (s *Service) Name(id string) string {
	m, err := s.find(id)
	if err != nil {
		return ""
	}
	return m.Name
}

// Check visits the machine with the saved fingerprint and always gives its row back, whatever the outcome.
func (s *Service) Check(ctx context.Context, id string) (Machine, error) {
	m, err := s.find(id)
	if err != nil {
		return m, err
	}
	r, _ := s.visit(ctx, openimage.Ask{Address: m.Address, Key: m.Key, Want: Fingerprint(m.HostKey), Full: true})
	// The store saves nothing of a visit that was cancelled.
	now, err := s.Store.Change(ctx, id, m.Rev, func(row *Machine) error {
		s.apply(row, r)
		return nil
	})
	if errors.Is(err, ErrMoved) { // the row changed meanwhile: what was found is older
		return now, nil
	}
	return now, err
}

// Accept takes the new fingerprint that the person confirmed, of the host or of the key file: was is the one that
// the page showed as old. With ErrMoved the row of now comes back.
func (s *Service) Accept(ctx context.Context, id, was, fingerprint string) (Machine, error) {
	m, err := s.find(id)
	if err != nil {
		return m, err
	}
	if fingerprint == "" || was == "" {
		return m, ErrInput
	}
	key := was == m.KeyPrint && fingerprint == m.OfferedPrint
	if !key && was != Fingerprint(m.HostKey) {
		return m, ErrMoved
	}
	ask := openimage.Ask{Address: m.Address, Key: m.Key, Want: fingerprint, Full: true}
	if key {
		ask.Want = Fingerprint(m.HostKey)
	}
	r, err := s.visit(ctx, ask)
	if err != nil {
		return m, err
	}
	return s.Store.Change(ctx, id, m.Rev, func(row *Machine) error {
		switch {
		case key && r.KeyPrint != fingerprint:
			return ErrMoved
		case key:
			row.KeyPrint = fingerprint
		default:
			row.HostKey = r.HostKey
		}
		s.apply(row, r)
		return nil
	})
}
