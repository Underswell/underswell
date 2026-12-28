package machines

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"

	"underswell/internal/openimage"
)

// Look enters an address once and says what is there; nothing is saved.
func (s *Service) Look(ctx context.Context, address, key string) (openimage.Entered, error) {
	address = openimage.CanonicalAddress(address)
	if !usable(address, key) {
		return openimage.Entered{}, ErrInput
	}
	if _, err := s.Store.List(); err != nil {
		return openimage.Entered{}, err
	}
	return s.visit(ctx, openimage.Ask{Address: address, Key: key})
}

// Add saves a machine that shows the fingerprint that the person confirmed and lets the key in.
func (s *Service) Add(ctx context.Context, name, address, key, fingerprint string) (Machine, error) {
	address = openimage.CanonicalAddress(address)
	if !usable(address, key) || !machineName.MatchString(name) || name == here || fingerprint == "" {
		return Machine{}, ErrInput
	}
	list, err := s.Store.List()
	if err != nil {
		return Machine{}, err
	}
	if slices.ContainsFunc(list, func(m Machine) bool { return m.Name == name }) {
		return Machine{}, ErrName
	}
	r, err := s.visit(ctx, openimage.Ask{Address: address, Key: key, Want: fingerprint, Full: true})
	if err != nil {
		return Machine{}, err
	}
	id := make([]byte, 8)
	rand.Read(id)
	m := Machine{ID: hex.EncodeToString(id), Name: name, Address: address, Key: key, KeyPrint: r.KeyPrint, HostKey: r.HostKey, Tools: []string{}}
	s.apply(&m, r)
	return s.Store.Add(ctx, m) // the name is checked again under the lock
}
