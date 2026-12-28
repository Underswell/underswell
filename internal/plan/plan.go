// Package plan is the plan format, its strict decoder and its shape checks. It is core: the
// sequencer imports it.
package plan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/writepaths"
)

// A plan is plans/<id>/: plan.json; per entry FenceFile, InputFile and an AfterFile for each path
// its edits change; and a BaseFile for a path's content at the base.
const (
	MaxFenceBytes = 4096 // internal/api/create.go:21
	MaxEntries    = 12
	Absent        = "absent"
	Pending       = "pending"
)

type Plan struct {
	Version    int     "json:\"version\""
	Note       string  "json:\"note\""
	NoteSHA256 string  "json:\"note_sha256\""
	Base       string  "json:\"base\""
	Entries    []Entry "json:\"entries\""
	Lane       string  // the plan's lane, optional: "" is the default lane (lanes delivery A)
}

// Entry is one task: Bases maps each path it changes to its digest before it, or Absent.
type Entry struct {
	Label    string            "json:\"label\""
	Kind     string            "json:\"kind\""
	WaitsFor string            "json:\"waits_for\""
	Bases    map[string]string "json:\"bases\""
	Edits    []Edit            "json:\"edits\""
	After    []string          // entries of other plans, "<plan>/<label>", that land before it (lanes delivery A)
}

// Edit is a quoted change: Old "" writes the file New, else Old (found once) becomes New.
type Edit struct {
	Path string "json:\"path\""
	Old  string "json:\"old\""
	New  string "json:\"new\""
}

// The ".txt" keeps the go tool and the guards off the copies of source files.
func FenceFile(label string) string       { return label + "/fence.txt" }
func InputFile(label string) string       { return label + "/input.json" }
func AfterFile(label, path string) string { return label + "/after/" + path + ".txt" }
func BaseFile(path string) string         { return "_base/" + path + ".txt" }

// CheckFence takes 1 to 4096 bytes of tab, line feed and printable ASCII.
func CheckFence(text string) error {
	if text == "" || len(text) > MaxFenceBytes {
		return fmt.Errorf("the fence has %d bytes", len(text))
	}
	for i := 0; i < len(text); i++ {
		if c := text[i]; c != '\n' && c != '\t' && (c < 0x20 || c > 0x7e) {
			return fmt.Errorf("the fence has byte 0x%02x at %d", c, i)
		}
	}
	return nil
}

// DecodeStrict reads exactly one object, rejecting repeated keys and unknown fields.
func DecodeStrict(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	first, err := d.Token()
	if err != nil {
		return err
	}
	if first != json.Delim('{') {
		return fmt.Errorf("expected a JSON object")
	}
	if err := checkJSONKeys(d, '{'); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		if err != nil {
			return err
		}
		return fmt.Errorf("data after JSON object")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

// checkJSONKeys consumes an opened object or array, checking every nested object.
func checkJSONKeys(d *json.Decoder, opening json.Delim) error {
	seen := map[string]bool{}
	for d.More() {
		if opening == '{' {
			token, err := d.Token()
			if err != nil {
				return err
			}
			key, ok := token.(string)
			if !ok {
				return fmt.Errorf("expected an object key")
			}
			if seen[key] {
				return fmt.Errorf("repeated JSON key %q", key)
			}
			seen[key] = true
		}
		token, err := d.Token()
		if err != nil {
			return err
		}
		if delim, ok := token.(json.Delim); ok {
			if err := checkJSONKeys(d, delim); err != nil {
				return err
			}
		}
	}
	_, err := d.Token()
	return err
}

// Decode reads the supported plan format.
func Decode(raw []byte) (Plan, error) {
	var p Plan
	if err := DecodeStrict(raw, &p); err != nil {
		return Plan{}, err
	}
	if p.Version != 1 {
		return Plan{}, fmt.Errorf("plan version %d is not 1", p.Version)
	}
	return p, nil
}

// Chain returns entries by predecessor, stopping at the end or a repeated label.
func (p Plan) Chain() []Entry {
	next := make(map[string]Entry, len(p.Entries))
	for _, e := range p.Entries {
		next[e.WaitsFor] = e
	}
	var chain []Entry
	seen := map[string]bool{}
	for label := ""; ; {
		e, ok := next[label]
		if !ok || seen[e.Label] {
			return chain
		}
		chain = append(chain, e)
		seen[e.Label] = true
		label = e.Label
	}
}

var (
	labelForm     = regexp.MustCompile(`^[A-Za-z0-9-]{1,32}$`)
	kindForm      = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	digestForm    = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	baseForm      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	noteForm      = regexp.MustCompile(`^docs/design-notes/[^/]+\.md$`)
	ownerDecision = regexp.MustCompile(`\bowner (?:decision )?([0-9]{4}-[0-9]{2}-[0-9]{2}-[0-9]+)\b`)
)

// P1b: Shape checks the plan's form, chain, fences and paths. (checked)
func Shape(dir map[string][]byte, ownerPaths, decisions []string) (Plan, []string) {
	raw, ok := dir["plan.json"]
	if !ok {
		return Plan{}, []string{"missing plan.json"}
	}
	p, err := Decode(raw)
	if err != nil {
		return Plan{}, []string{fmt.Sprintf("plan.json: %v", err)}
	}
	var refusals []string
	refuse := func(format string, args ...any) {
		refusals = append(refusals, fmt.Sprintf(format, args...))
	}
	if !noteForm.MatchString(p.Note) || writepaths.Check([]string{p.Note}) != nil {
		refuse("invalid note %q", p.Note)
	}
	if !digestForm.MatchString(p.NoteSHA256) {
		refuse("invalid note_sha256 %q", p.NoteSHA256)
	}
	if !baseForm.MatchString(p.Base) {
		refuse("invalid base %q", p.Base)
	}
	if len(p.Entries) == 0 || len(p.Entries) > MaxEntries {
		refuse("plan has %d entries; want 1 to %d", len(p.Entries), MaxEntries)
	}
	if len(ownerPaths) == 0 {
		refuse("no owner paths given")
	}
	refusals = append(refusals, laneRefusals(p)...)
	labels := map[string]bool{}
	for _, e := range p.Entries {
		if !labelForm.MatchString(e.Label) {
			refuse("entry %q: invalid label", e.Label)
		}
		if labels[e.Label] {
			refuse("entry %q: repeated label", e.Label)
		}
		labels[e.Label] = true
	}
	allowed := map[string]bool{"plan.json": true}
	waited := map[string]bool{}
	heads := 0
	for _, e := range p.Entries {
		if !kindForm.MatchString(e.Kind) {
			refuse("entry %q: invalid kind %q", e.Label, e.Kind)
		}
		if e.WaitsFor == "" {
			heads++
		} else if !labels[e.WaitsFor] {
			refuse("entry %q: unknown predecessor %q", e.Label, e.WaitsFor)
		}
		if waited[e.WaitsFor] {
			refuse("entry %q: predecessor %q is waited for twice", e.Label, e.WaitsFor)
		}
		waited[e.WaitsFor] = true
		for _, file := range []string{InputFile(e.Label), FenceFile(e.Label)} {
			allowed[file] = true
			if _, ok := dir[file]; !ok {
				refuse("entry %q: missing %s", e.Label, file)
			}
		}
		if fence, ok := dir[FenceFile(e.Label)]; ok {
			text := string(fence)
			if err := CheckFence(text); err != nil {
				refuse("entry %q: %v", e.Label, err)
			}
			for _, match := range ownerDecision.FindAllStringSubmatch(text, -1) {
				if !slices.Contains(decisions, match[1]) {
					refuse("entry %q: unknown owner decision %s", e.Label, match[1])
				}
			}
		}
		if len(e.Bases) == 0 {
			refuse("entry %q: no bases", e.Label)
		}
		paths := make([]string, 0, len(e.Bases))
		for path := range e.Bases {
			paths = append(paths, path)
		}
		slices.Sort(paths)
		for _, path := range paths {
			allowed[BaseFile(path)] = true
			if path == writepaths.All || strings.HasSuffix(path, "/") || writepaths.Check([]string{path}) != nil {
				refuse("entry %q: invalid base file path %q", e.Label, path)
			}
			digest := e.Bases[path]
			if digest != Absent && digest != Pending && digest != Derived && !digestForm.MatchString(digest) {
				refuse("entry %q: invalid base digest for %q", e.Label, path)
			}
			if len(ownerPaths) != 0 {
				overlap := writepaths.Allows(ownerPaths, path)
				for _, owner := range ownerPaths {
					overlap = overlap || writepaths.Allows([]string{path, strings.TrimSuffix(path, "/") + "/"}, strings.TrimSuffix(owner, "/"))
				}
				if overlap {
					refuse("entry %q: base path %q overlaps an owner path", e.Label, path)
				}
			}
		}
	}
	if heads != 1 {
		for _, e := range p.Entries {
			if heads == 0 || e.WaitsFor == "" {
				refuse("entry %q: chain has %d heads; want one", e.Label, heads)
			}
		}
	}
	reached := map[string]bool{}
	for _, e := range p.Chain() {
		reached[e.Label] = true
	}
	for _, e := range p.Entries {
		if !reached[e.Label] {
			refuse("entry %q: not reached from the chain head", e.Label)
		}
	}
	files := make([]string, 0, len(dir))
	for file := range dir {
		files = append(files, file)
	}
	slices.Sort(files)
	for _, file := range files {
		if allowed[file] {
			continue
		}
		after := false
		for _, e := range p.Entries {
			if strings.HasPrefix(file, e.Label+"/after/") && strings.HasSuffix(file, ".txt") {
				after = true
				break
			}
		}
		if !after {
			refuse("unexpected file %q", file)
		}
	}
	return p, refusals
}
