package sequencer

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"underswell/internal/plan"
	"underswell/internal/storage"
)

// A plan is read from the approved review artifact of its Planner task, the diff whose digest the
// approval is bound to, and decoded by the core plan format. Its entries are trusted as reviewed.

// ErrNotApproved is a review artifact that is not the approved diff: its plan is not registered.
var ErrNotApproved = errors.New("the review artifact is not the approved diff")

// Entry is one entry as the sequencer creates it, in chain order: its label, its instruction (the
// entry's fence) and its product input.
type Entry struct {
	Label, Instruction string
	Input              []byte
	Lane               string   // the plan's lane, the same in every entry (lanes A)
	After              []string // the entries of other plans that land before it, "<plan>/<label>"
}

// Source reads plan planID from art, whose approval is bound to the digest approved. ErrNotApproved
// refuses an artifact that is incomplete or not that diff; any other error is why the plan does not
// decode. SQ5b: the plan is read from the approved diff only. (checked) PLD4: each input is handed on
// with its placeholders resolved. (checked)
func Source(art storage.StoredReviewArtifact, approved, planID string) ([]Entry, error) {
	if !art.Complete || art.DiffDigest != approved || storage.DiffDigest(art.Diff) != approved {
		return nil, ErrNotApproved
	}
	prefix := "plans/" + planID + "/"
	files := map[string][]byte{}
	lines := strings.Split(string(art.Diff), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i := 0; i < len(lines); {
		if !strings.HasPrefix(lines[i], "diff --git ") {
			i++
			continue
		}
		end := i + 1
		for end < len(lines) && !strings.HasPrefix(lines[end], "diff --git ") {
			end++
		}
		block := lines[i:end]
		i = end
		oldPath, path, ok := strings.Cut(strings.TrimPrefix(block[0], "diff --git a/"), " b/")
		if !strings.HasPrefix(oldPath, prefix) && !strings.HasPrefix(path, prefix) {
			continue
		}
		if !ok || oldPath != path || block[0] != "diff --git a/"+path+" b/"+path {
			return nil, fmt.Errorf("invalid plan diff header %q", block[0])
		}
		content, err := addedPlanFile(block, path)
		if err != nil {
			return nil, err
		}
		name := strings.TrimPrefix(path, prefix)
		if _, exists := files[name]; exists {
			return nil, fmt.Errorf("repeated plan file %q", path)
		}
		files[name] = content
	}
	p, err := plan.Decode(files["plan.json"])
	if err != nil {
		return nil, err
	}
	chain := p.Chain()
	if len(p.Entries) < 1 || len(p.Entries) > plan.MaxEntries || len(chain) != len(p.Entries) {
		return nil, errors.New("the plan does not form one complete chain of 1 to 12 entries")
	}
	entries := make([]Entry, 0, len(chain))
	for _, e := range chain {
		fence, hasFence := files[plan.FenceFile(e.Label)]
		input, hasInput := files[plan.InputFile(e.Label)]
		if !hasFence || !hasInput {
			return nil, fmt.Errorf("entry %q is missing its fence or input", e.Label)
		}
		resolved, err := plan.Resolve(files, e.Label, input)
		if err != nil {
			return nil, err
		}
		entries = append(entries, Entry{Label: e.Label, Instruction: string(fence), Input: resolved, Lane: p.Lane, After: e.After})
	}
	return entries, nil
}

// addedPlanFile reads the single addition hunk emitted by git for a regular new file.
func addedPlanFile(block []string, path string) ([]byte, error) {
	invalid := func() ([]byte, error) {
		return nil, fmt.Errorf("invalid added plan file %q", path)
	}
	if len(block) < 3 || block[1] != "new file mode 100644" {
		return invalid()
	}
	var content []byte
	if len(block) > 3 {
		if len(block) < 7 || block[3] != "--- /dev/null" || block[4] != "+++ b/"+path {
			return invalid()
		}
		rangeText := strings.TrimSuffix(strings.TrimPrefix(block[5], "@@ -0,0 +"), " @@")
		lineCount := 1
		if rangeText != "1" {
			var err error
			lineCount, err = strconv.Atoi(strings.TrimPrefix(rangeText, "1,"))
			if err != nil || lineCount < 2 || rangeText != fmt.Sprintf("1,%d", lineCount) {
				return invalid()
			}
		}
		if block[5] != "@@ -0,0 +"+rangeText+" @@" {
			return invalid()
		}
		body := block[6:]
		noNewline := len(body) > 0 && body[len(body)-1] == "\\ No newline at end of file"
		if noNewline {
			body = body[:len(body)-1]
		}
		if len(body) != lineCount {
			return invalid()
		}
		for _, line := range body {
			if !strings.HasPrefix(line, "+") {
				return invalid()
			}
			content = append(content, line[1:]...)
			content = append(content, '\n')
		}
		if noNewline {
			content = content[:len(content)-1]
		}
	}
	blob := sha1.New()
	fmt.Fprintf(blob, "blob %d\x00", len(content))
	blob.Write(content)
	if block[2] != fmt.Sprintf("index %s..%x", strings.Repeat("0", 40), blob.Sum(nil)) {
		return invalid()
	}
	return content, nil
}
