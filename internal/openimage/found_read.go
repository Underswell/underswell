package openimage

import (
	"strconv"
	"strings"
)

// Found is what a machine said of itself. Whole: its list reached the end. Partial: a value was not got or was cut.
type Found struct {
	System, Version, Free string // system: linux, macos or windows
	Tools                 []string
	Whole, Partial        bool
}

// read takes the list's lines into f and says whether the list reached its end. Nothing else is believed: a value
// is cut at 200 bytes and at most 20 tools are kept; whatever is left out so makes f Partial.
func (f *Found) read(out string) (whole bool) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		name, value, _ := strings.Cut(line, "=")
		f.Partial = f.Partial || name == "cut" || len(value) > 200
		value = strings.ToValidUTF8(value[:min(len(value), 200)], "")
		switch {
		case line == foundEnd:
			f.Whole, f.Partial = true, f.Partial || f.Version == ""
			return true
		case name == "version" && value != "()":
			f.Version = strings.TrimSpace(value)
		case name == "free_kb":
			if kb, err := strconv.ParseUint(value, 10, 64); err == nil {
				f.Free = strconv.FormatUint(kb/(1000*1000*1000/1024), 10) + " GB"
			} else {
				f.Partial = true
			}
		case name == "tool" && value != "":
			if len(f.Tools) < 20 {
				f.Tools = append(f.Tools, value)
			} else {
				f.Partial = true
			}
		}
	}
	return false
}
