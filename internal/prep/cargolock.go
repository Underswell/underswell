package prep

import (
	"strconv"
	"strings"
)

// quote is the double quote.
const quote = string(rune(34))

// cratesIO are the two forms of the public registry in a Cargo.lock source line.
var cratesIO = []string{"registry+https://github.com/rust-lang/crates.io-index", "sparse+https://index.crates.io/"}

// CargoSources checks the sources of the crates in a Cargo.lock (owner requirement R-1, slice 3): the project's lock
// file is the source of truth, and the preparation resolves exactly the locked crates from crates.io. A crate from a
// git repository, another registry or a path outside the workspace has no source Underswell controls, so it is
// refused by name; crates of the workspace itself have no source line. The lock is read as the plain TOML cargo writes,
// with spaces or tabs around the equals sign; a line in any other form is refused with its line number (a *LockError).
func CargoSources(lock string) error {
	var name, version string
	var bad []string
	first, arr, need, inTable, opened, openedAt := 0, false, false, false, "", 0
	lines := strings.Split(strings.TrimPrefix(lock, lockBom), nl)
	for i, raw := range lines {
		// A carriage return is the end of a line only as the first half of a CRLF; one anywhere else, like any other
		// control character but the tab, is no TOML (fourth review: a bare one after an array comma was taken for blanks).
		if i < len(lines)-1 && strings.HasSuffix(raw, cr) {
			raw = raw[:len(raw)-1]
		}
		l := strings.Trim(raw, lockBlank)
		if lockControl(l) {
			return lockSyntax(i+1, l)
		}
		if l == "" || l[:1] == "#" {
			continue
		}
		it := lockLine(l, arr, need)
		if it.open && !arr {
			opened, openedAt = l, i+1
		}
		arr, need = it.open, it.open && arr && it.noComma
		switch {
		case !it.ok || !it.str && (it.key == "name" || it.key == "source" || it.key == "version" && inTable):
			return lockSyntax(i+1, l)
		case it.table:
			name, version, inTable = "", "", true
		case it.key == "name":
			name = it.val
		case it.key == "version":
			version = it.val
		case it.key == "source" && !isCratesIO(it.val):
			if len(bad) == 0 {
				first = i + 1
			}
			bad = append(bad, name+" "+version+" from "+it.val)
		}
	}
	if arr {
		return lockSyntax(openedAt, opened)
	}
	if len(bad) == 0 {
		return nil
	}
	more := ""
	if len(bad) > 1 {
		more = " (and " + strconv.Itoa(len(bad)-1) + " more)"
	}
	return &LockError{Line: first, What: "a crate that is not from crates.io", Msg: "prep: the crate " + bad[0] + more + " does not come from crates.io: Cargo.lock names the sources, and only crates.io is allowed; a company registry must be defined in the console"}
}

// cr is the carriage return.
const cr = string(rune(13))

// lockControl says whether l holds a control character that TOML never allows in a line: any below the space but the
// tab, or the delete character.
func lockControl(l string) bool {
	for i := 0; i < len(l); i++ {
		if c := l[i]; c < 32 && c != 9 || c == 127 {
			return true
		}
	}
	return false
}

func isCratesIO(src string) bool {
	for _, c := range cratesIO {
		if src == c {
			return true
		}
	}
	return false
}
