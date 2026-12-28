package tdd

import (
	"bytes"
	"encoding/json"
	"strings"
)

// libtestBuildErrorBytes bounds the compiler's error text a failed Rust build adds to its package error: the size of
// one failure_excerpt section, so the excerpt keeps all of it.
const libtestBuildErrorBytes = failureSectionBytes

// libtestBuildErrors is the compiler's own error text in the standard output of a failed cargo build (cargo build
// --message-format=json prints each diagnostic there as a compiler-message line and only its progress on standard
// error): the rendered text of every message whose level is an error, once each, in the order cargo printed them, cut to
// libtestBuildErrorBytes. A line that is not such a message is skipped; no error message gives "".
func libtestBuildErrors(stdout []byte) string {
	var out strings.Builder
	seen := map[string]bool{}
	for _, line := range bytes.Split(stdout, []byte(profileNL)) {
		var m struct {
			Reason  string
			Message struct{ Level, Rendered string }
		}
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &m) != nil || m.Reason != "compiler-message" {
			continue
		}
		text := strings.TrimRight(m.Message.Rendered, profileNL)
		if !strings.HasPrefix(m.Message.Level, "error") || text == "" || seen[text] {
			continue
		}
		seen[text] = true
		out.WriteString(text + profileNL)
		if out.Len() > 2*libtestBuildErrorBytes {
			break
		}
	}
	text, _ := excerptHead(strings.TrimRight(out.String(), profileNL), libtestBuildErrorBytes)
	return text
}
