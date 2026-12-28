package installcli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"underswell/internal/imagetrust"
)

// managedRecord is the record in the state directory of the hosts underswell itself listed in daemon.json: one host per
// line, no secret. Only a host in it is ever taken out of daemon.json again; a host that was listed before, or that the
// account listed by hand, is never touched.
const managedRecord = "insecure-managed"

// loadManaged reads the record of dir: none when there is none; a line that is not a host is an error.
func loadManaged(dir string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, managedRecord))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("the record of managed hosts could not be read")
	}
	var hosts []string
	for _, h := range strings.Fields(string(raw)) {
		if imagetrust.CheckHost(h) != nil {
			return nil, errors.New("the record of managed hosts holds a line that is not a host: " + managedRecord + " in the state directory")
		}
		hosts = append(hosts, h)
	}
	return hosts, nil
}

// setManaged records host as managed (on) or not, whole or not at all; an empty record is removed.
func setManaged(dir, host string, on bool) error {
	hosts, err := loadManaged(dir)
	if err != nil {
		return err
	}
	hosts = slices.DeleteFunc(hosts, func(h string) bool { return h == host })
	if on {
		hosts = append(hosts, host)
	}
	slices.Sort(hosts)
	if saveWord(dir, managedRecord, strings.Join(hosts, newline)) != nil {
		return errors.New("the record of managed hosts could not be written")
	}
	return nil
}

// listedHosts is the insecure-registries of the daemon.json at path: none when the file is not there.
func listedHosts(path string) ([]string, error) {
	doc, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("daemon.json could not be read")
	}
	return insecureOf(doc)
}
