package tdd

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strings"
)

// observerWindows1252 holds the characters of the bytes 128 to 159 in windows-1252.
var observerWindows1252 = [32]rune{
	0x20AC, 0x81, 0x201A, 0x192, 0x201E, 0x2026, 0x2020, 0x2021, 0x2C6, 0x2030, 0x160, 0x2039, 0x152, 0x8D, 0x17D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x2DC, 0x2122, 0x161, 0x203A, 0x153, 0x9D, 0x17E, 0x178,
}

// observerCharset reads a pom in the charset its declaration names (UTF-8 never comes here); another one says nothing.
func observerCharset(label string, r io.Reader) (io.Reader, error) {
	name := strings.ToLower(label)
	if name != "iso-8859-1" && name != "windows-1252" && name != "us-ascii" {
		return nil, errors.New("charset not read: " + label)
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var text strings.Builder
	for _, c := range raw {
		switch {
		case c < 128 || name == "iso-8859-1" || name == "windows-1252" && c >= 160:
			text.WriteRune(rune(c))
		case name == "windows-1252":
			text.WriteRune(observerWindows1252[c-128])
		default:
			text.WriteRune(0xFFFD)
		}
	}
	return strings.NewReader(text.String()), nil
}

// observerModules reports whether the root pom.xml of a Maven run lists a module outside its profiles, so that Maven
// ends a build of the project with a reactor summary. A pom that cannot be read or parsed says no.
func observerModules(a ObserverArgs, sys ObserverSystem) bool {
	raw, err := sys.ReadFile(path.Join(a.Dir, "pom.xml"))
	if err != nil {
		return false
	}
	d := xml.NewDecoder(bytes.NewReader(raw))
	d.CharsetReader = observerCharset
	var open []string
	for {
		token, err := d.Token()
		if err != nil {
			return false
		}
		switch t := token.(type) {
		case xml.StartElement:
			open = append(open, t.Name.Local)
			if strings.Join(open, "/") == "project/modules/module" {
				return true
			}
		case xml.EndElement:
			open = open[:len(open)-1]
		}
	}
}
