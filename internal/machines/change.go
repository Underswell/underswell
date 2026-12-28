package machines

import (
	"context"
	"slices"
)

// sameKey names the machines of list, m apart, that use m's key.
func sameKey(list []Machine, m Machine) (names []string) {
	for _, o := range list {
		if o.ID != m.ID && o.KeyPrint == m.KeyPrint {
			names = append(names, o.Name)
		}
	}
	return names
}

// Add writes a new record; a name is taken once.
func (s *Store) Add(ctx context.Context, m Machine) (Machine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.read()
	if err != nil {
		return m, err
	}
	if slices.ContainsFunc(list, func(o Machine) bool { return o.Name == m.Name }) {
		return m, ErrName
	}
	m.SameKey = sameKey(list, m)
	return m, s.write(ctx, append(list, m))
}

// Change applies change to the record of id and writes it, only if it is still there at revision rev: what a slow
// check found brings back no removed machine and undoes nothing newer. change may refuse; then nothing is written.
func (s *Store) Change(ctx context.Context, id string, rev int, change func(*Machine) error) (Machine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.read()
	if err != nil {
		return Machine{}, err
	}
	i := slices.IndexFunc(list, func(m Machine) bool { return m.ID == id })
	if i < 0 {
		return Machine{}, ErrUnknown
	}
	if list[i].Rev != rev {
		list[i].SameKey = sameKey(list, list[i])
		return list[i], ErrMoved
	}
	old := list[i]
	now := old
	if err := change(&now); err != nil {
		return old, err
	}
	now.Rev++
	now.SameKey = sameKey(list, now)
	list[i] = now
	if err := s.write(ctx, list); err != nil {
		return old, err
	}
	return now, nil
}

// Remove deletes the record of id.
func (s *Store) Remove(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.read()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(m Machine) bool { return m.ID == id })
	if i < 0 {
		return ErrUnknown
	}
	return s.write(ctx, slices.Delete(list, i, i+1))
}
