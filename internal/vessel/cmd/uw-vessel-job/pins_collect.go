package main

import (
	"errors"
	"fmt"
)

// pinHost is everything the pins verb reads from the machine; the Darwin helper fills it with the
// real sources (pins_darwin.go) and a check fills it with fakes.
type pinHost struct {
	getenv    func(string) string
	workspace func() (string, error)
	account   func() (string, int, error)
	helper    func() (string, error)
	resolve   func(string) (string, error)
	lookPath  func(string) (string, error)
	hashFile  func(string) (string, error)
	hashTree  func(string) (string, error)
	sysctl    func(string) (string, error)
	firstLine func(argv ...string) (string, error)
	ops       pinOps
}

// errNoHostSource refuses a host that lacks one of its sources: a missing source is named, never called.
var errNoHostSource = errors.New("the host has no source")

// missingSource names the first source of the host that is not set, or "" when the host is whole.
func (h pinHost) missingSource() string {
	for _, s := range []struct {
		name string
		set  bool
	}{
		{"getenv", h.getenv != nil}, {"workspace", h.workspace != nil}, {"account", h.account != nil},
		{"helper", h.helper != nil}, {"resolve", h.resolve != nil}, {"lookPath", h.lookPath != nil},
		{"hashFile", h.hashFile != nil}, {"hashTree", h.hashTree != nil}, {"sysctl", h.sysctl != nil},
		{"firstLine", h.firstLine != nil}, {"ops.dial", h.ops.dial != nil}, {"ops.open", h.ops.open != nil},
		{"ops.create", h.ops.create != nil}, {"ops.shm", h.ops.shm != nil}, {"ops.lookup", h.ops.lookup != nil},
	} {
		if !s.set {
			return s.name
		}
	}
	return ""
}

// pinCollector gathers values by key and remembers every failure; none is skipped.
type pinCollector struct {
	h    pinHost
	vals map[string]string
	errs []error
}

func (c *pinCollector) put(key, value string, err error) {
	if err != nil {
		c.errs = append(c.errs, fmt.Errorf("%s: %w", key, err))
		return
	}
	c.vals[key] = value
}

func (c *pinCollector) file(key, path string) {
	v, err := c.h.hashFile(path)
	c.put(key, v, err)
}

func (c *pinCollector) tree(key, path string) {
	v, err := c.h.hashTree(path)
	c.put(key, v, err)
}

func (c *pinCollector) sys(key, name string) {
	v, err := c.h.sysctl(name)
	c.put(key, v, err)
}

func (c *pinCollector) line(key string, argv ...string) {
	v, err := c.h.firstLine(argv...)
	c.put(key, v, err)
}

// result renders the values, or returns every failure together; nothing is rendered on a failure.
func (c *pinCollector) result() (string, error) {
	if err := errors.Join(c.errs...); err != nil {
		return "", err
	}
	return renderPins(c.vals)
}
