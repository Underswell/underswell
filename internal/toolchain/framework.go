package toolchain

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var netTarget = regexp.MustCompile("(?i)^net(?:([0-9]+)[.]0|([5-9]))(-[a-z]+[0-9.]*)?$")

// Framework reads a netN.0 target framework in any casing, and net5 to net9 for net5.0 to net9.0 as NuGet does: its
// major, and its platform suffix such as -windows. The SDK choice, the runtime choice and the notices all read a
// target here. net10, net45 and the like stay .NET Framework names.
func Framework(value string) (major int, platform string, ok bool) {
	m := netTarget.FindStringSubmatch(value)
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.Atoi(m[1] + m[2])
	return n, strings.ToLower(m[3]), err == nil
}

// readTargetFrameworks reads the text of every TargetFramework and TargetFrameworks element as XML gives it: CDATA and
// entities decoded, comments and attributes left out, so a Condition is not evaluated. A value that names an MSBuild
// property is refused. A file that is not readable XML, or holds a second top element, declares and refuses nothing and
// is only named (FrameworkNotices): the whole file is read before either is decided.
func readTargetFrameworks(file string, data []byte) ([]Declared, error) {
	var out []Declared
	var refused error
	var text strings.Builder
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = latin1
	depth, open, line, roots := 0, 0, 0, 0
	for {
		at, _ := dec.InputPos()
		token, err := dec.Token()
		if err == io.EOF && roots == 1 {
			if refused != nil {
				return nil, refused
			}
			return out, nil
		}
		if err != nil {
			return []Declared{{"dotnet", "unreadable-project", file, file, 1}}, nil
		}
		switch t := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
			if open == 0 && (t.Name.Local == "TargetFramework" || t.Name.Local == "TargetFrameworks") {
				open, line = depth, at
				text.Reset()
			}
		case xml.CharData:
			if depth == open {
				text.Write(t)
			}
		case xml.EndElement:
			if depth == open {
				open = 0
				value := text.String()
				if strings.Contains(value, "$(") && refused == nil {
					refused = &Refusal{"the target framework " + value, file, line, "an MSBuild property is not evaluated; write the framework names"}
				}
				for _, f := range strings.Split(value, ";") {
					if f = strings.TrimSpace(f); f != "" {
						out = append(out, Declared{"dotnet", "target-framework", f, file, line})
					}
				}
			}
			depth--
		}
	}
}

// latin1 reads a file of a declared single byte encoding byte for byte, each byte as the Latin-1 character: every byte
// is then a valid character, and the element and framework names, all ASCII, stay as they are.
func latin1(_ string, r io.Reader) (io.Reader, error) {
	raw, err := io.ReadAll(r)
	text := make([]byte, 0, len(raw))
	for _, b := range raw {
		text = utf8.AppendRune(text, rune(b))
	}
	return bytes.NewReader(text), err
}
