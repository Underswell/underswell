package plan

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"unicode/utf8"
)

// lossy is an escape that a decoder may read as a replacement character, or that stands for one.
var lossy = regexp.MustCompile(regexp.QuoteMeta(string(rune(92))) + "u([dD][89a-fA-F]|[fF]{3}[dD])") // 92: the backslash

// plain reports whether every decoder reads input as it is written: one object, each key one of kinds, written exactly
// so and once, each value of its key's kind ('0' a number, '"' a string, '[' an array of strings), and no string with
// invalid UTF-8, a replacement character or an escape of a surrogate. A token error gives no token, which is no kind.
func plain(input []byte, kinds map[string]byte) bool {
	// ContainsRune finds invalid UTF-8 too when it is asked for RuneError.
	if bytes.ContainsRune(input, utf8.RuneError) || lossy.Match(input) || !json.Valid(input) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(input))
	d.UseNumber() // a number beyond float64 is no error: the scan goes on to the keys after it
	if first, _ := d.Token(); first != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		from := d.InputOffset()
		token, _ := d.Token()
		key, _ := token.(string)
		if seen[key] || !bytes.HasSuffix(input[from:d.InputOffset()], []byte(strconv.Quote(key))) {
			return false
		}
		seen[key] = true
		value, _ := d.Token()
		var fits bool
		switch kinds[key] { // no case for the zero kind of an unknown key
		case '0':
			_, fits = value.(json.Number)
		case '"':
			_, fits = value.(string)
		case '[':
			fits = value == json.Delim('[')
			for fits && d.More() {
				element, _ := d.Token()
				_, fits = element.(string)
			}
			d.Token() // the end of the array
		}
		if !fits {
			return false
		}
	}
	return true
}
