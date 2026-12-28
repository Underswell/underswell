// Package machines keeps the records of the computers that open projects can run on: one file in a volume that only
// the server writes. A record names the key file by its path, never its content.
package machines

import (
	"errors"
	"sync"
)

// Machine is one record. ID is random and never used again.
type Machine struct {
	ID       string `json:"id"`
	Rev      int    `json:"rev"` // counts the changes of this row
	Name     string `json:"name"`
	Address  string `json:"address"` // USER@HOST or USER@HOST:PORT
	Key      string `json:"key"`     // the path of the key file on the server
	KeyPrint string `json:"key_print"`
	HostKey  string `json:"host_key"` // one known_hosts line

	State   string   `json:"state"`
	Reason  string   `json:"reason"`
	Checked string   `json:"checked"`
	System  string   `json:"system"`
	Version string   `json:"version"`
	Free    string   `json:"free"`
	Tools   []string `json:"tools"`

	Offered      string `json:"offered"`       // another host fingerprint that the last check saw
	OfferedPrint string `json:"offered_print"` // another key fingerprint that the last check saw

	SameKey []string `json:"-"` // the other machines with this key, as the store had them at the write
}

var (
	ErrUnknown  = errors.New("there is no machine of that id")
	ErrName     = errors.New("there is a machine of that name")
	ErrMoved    = errors.New("the machine changed meanwhile")
	ErrNoVolume = errors.New("Machines need the installed form")
)

// Store is the file of records in Dir. Every change is written whole, under one lock.
type Store struct {
	Dir string

	mu     sync.Mutex
	rename func(from, to string) error // nil: os.Rename, the only one the product uses
}
