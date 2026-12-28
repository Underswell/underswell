package machines

import (
	"errors"
	"maps"
	"slices"

	"underswell/internal/openimage"
)

// View is one row of the console's list.
type View struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Address string   `json:"address"`
	Key     string   `json:"key"`
	State   string   `json:"state"`
	Reason  string   `json:"reason"`
	System  string   `json:"system"`
	Version string   `json:"version"`
	Free    string   `json:"free"`
	Tools   []string `json:"tools"`
	Checked string   `json:"checked"`

	Projects []string `json:"projects"`
	// ProjectsUnread says that Projects is empty because they could not be read.
	ProjectsUnread bool `json:"projects_unread,omitempty"`

	Fingerprint  string `json:"fingerprint"`
	KeyPrint     string `json:"key_print"`
	Offered      string `json:"offered"`
	OfferedPrint string `json:"offered_print"`

	// SameKey names, in the answer to a change, the other machines that use this key file's key; OpenAgain, after a
	// new fingerprint, the projects that hold the old one until they are added again.
	SameKey   []string `json:"same_key,omitempty"`
	OpenAgain []string `json:"open_again,omitempty"`
	// After a new fingerprint, the projects without an image whose key volume names the address; KeysUnread, that a
	// volume could not be read.
	KeysLeft   []string `json:"keys_left,omitempty"`
	KeysUnread bool     `json:"keys_unread,omitempty"`
}

// ErrBusy refuses the removal of a machine that projects name.
var ErrBusy = errors.New("projects run there")

// Row is the record m as a row, with the projects whose newest image has its id.
func Row(m Machine, images map[string][]openimage.Image) View {
	return View{ID: m.ID, Name: m.Name, Address: m.Address, Key: m.Key, State: m.State, Reason: m.Reason, System: m.System,
		Version: m.Version, Free: m.Free, Tools: append([]string{}, m.Tools...), Checked: m.Checked, SameKey: m.SameKey,
		Projects:    on(images, func(i openimage.Image) bool { return i.Machine == m.ID }),
		Fingerprint: Fingerprint(m.HostKey), KeyPrint: m.KeyPrint, Offered: m.Offered, OfferedPrint: m.OfferedPrint}
}

// naming are the names of the projects with any image that has the id: an older image holds the machine too.
func naming(images map[string][]openimage.Image, id string) []string {
	names := []string{}
	for _, name := range slices.Sorted(maps.Keys(images)) {
		if slices.ContainsFunc(images[name], func(i openimage.Image) bool { return i.Machine == id }) {
			names = append(names, name)
		}
	}
	return names
}

// on are the names of the projects whose newest image is wanted.
func on(images map[string][]openimage.Image, wanted func(openimage.Image) bool) []string {
	names := []string{}
	for _, name := range slices.Sorted(maps.Keys(images)) {
		if had := images[name]; len(had) > 0 && wanted(had[len(had)-1]) {
			names = append(names, name)
		}
	}
	return names
}

// here is the server's own row; its projects are those with no machine.
func hereRow(images map[string][]openimage.Image) View {
	return View{Name: here, State: Answers, System: "linux", Tools: []string{},
		Projects: on(images, func(i openimage.Image) bool { return i.On == "" })}
}
