package tdd

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"path"
	"path/filepath"
	"strings"
)

// The file of a pytest case is the one pytest collected it from, which a test class inherited from another file does
// not name in its file attribute: that attribute says where the function is defined. The observer's plugin
// (pytest_plugin.go) puts pytest's own answer in a property of each case: the collecting file's absolute path, then the
// node id's parts after it. classname and the run folder's files are never read for it.

const pytestCollectedProperty = "uw_collected"

// pytestCollected reads a report DecodeJUnit accepted again: for each case, in the cases' order, the values of its
// properties of that name. Like DecodeJUnit it does not look inside system-out and system-err.
func pytestCollected(raw []byte) [][]string {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte(string(rune(0xfeff))))))
	var out [][]string
	inCase := false
	for {
		tok, err := d.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch name := t.Name.Local; {
			case name == "testcase":
				out, inCase = append(out, nil), true
			case name == "property" && inCase && junitAttr(t, "name") == pytestCollectedProperty:
				out[len(out)-1] = append(out[len(out)-1], junitAttr(t, "value"))
			case name == "system-out" || name == "system-err" || name == "properties" && !inCase:
				if d.Skip() != nil {
					return out
				}
			}
		case xml.EndElement:
			inCase = inCase && t.Name.Local != "testcase"
		}
	}
}

// pytestRunFolder is the absolute path of the run folder, which -C . gives relative; "" when none is given.
func pytestRunFolder(runFolder []string) string {
	root := strings.Join(runFolder, "")
	if at, err := filepath.Abs(root); err == nil && root != "" {
		return at
	}
	return root
}

// pytestCollectedAt is the file under the run folder root, and the node id's parts after it, that a case's one property
// says; ok is false for no property, more than one, one that cannot be read and a file that is not ".py". outside says
// the property was read and names a file that is not under root, which is not the same as no property.
func pytestCollectedAt(values []string, root string) (file string, parts []string, ok, outside bool) {
	var v []string
	if root == "" || len(values) != 1 || json.Unmarshal([]byte(values[0]), &v) != nil || len(v) < 2 {
		return "", nil, false, false
	}
	file, ok = strings.CutPrefix(v[0], root+"/")
	if !ok || path.Clean(v[0]) != v[0] {
		return "", nil, false, true
	}
	return file, v[1:], strings.HasSuffix(file, ".py"), false
}
