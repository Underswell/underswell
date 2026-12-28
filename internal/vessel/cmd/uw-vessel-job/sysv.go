package main

import (
	"errors"
	"fmt"
	"io"
)

// sysvHost is what the sweep and the census need from the machine: who this account is, the ipcs
// listing, and the removal of one object. The helper's real one is in sweep_darwin.go.
type sysvHost struct {
	account func() (name string, uid uint32, err error)
	list    func() (string, error)
	remove  func(object sysvObject) error
}

// heldObjects lists what the helper's own account holds, or says why it cannot: a listing that
// cannot be read or attributed yields no objects and an error, so nothing is removed from it.
func heldObjects(host sysvHost) ([]sysvObject, error) {
	name, uid, err := host.account()
	if err != nil {
		return nil, err
	}
	if name == "" || uid == 0 {
		return nil, errors.New("the helper account is unknown or root")
	}
	text, err := host.list()
	if err != nil {
		return nil, err
	}
	rows, err := parseSysvListing(text)
	if err != nil {
		return nil, err
	}
	return heldBy(rows, name, uid), nil
}

// sweepSysv removes every System V object the account holds as owner or as creator. Every removal is
// tried; the errors are joined.
func sweepSysv(host sysvHost) error {
	held, err := heldObjects(host)
	if err != nil {
		return err
	}
	var failed []error
	for _, object := range held {
		if err := host.remove(object); err != nil {
			failed = append(failed, fmt.Errorf("remove %c %d: %w", object.kind, object.id, err))
		}
	}
	return errors.Join(failed...)
}

// censusSysv writes the objects the account still holds, one "kind ID" line each, and nothing else.
// It writes only after the whole listing was attributed.
func censusSysv(host sysvHost, w io.Writer) error {
	held, err := heldObjects(host)
	if err != nil {
		return err
	}
	var text []byte
	for _, object := range held {
		text = fmt.Appendf(text, "%c %d"+sysvLF, object.kind, object.id)
	}
	_, err = w.Write(text)
	return err
}
