package plan

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// sortNames puts the strings of the JSON array list in the byte order of their values, in place: each keeps its spelling,
// and the space and commas stay. All but an array of strings with no two equal stays as it is.
func sortNames(list []byte) {
	type item struct {
		name       string
		raw        json.RawMessage
		start, end int
	}
	d := json.NewDecoder(bytes.NewReader(list))
	if first, _ := d.Token(); first != json.Delim('[') || !json.Valid(list) {
		return
	}
	var items []item
	for d.More() {
		var next item
		d.Decode(&next.raw) // cannot fail: the list is valid JSON
		next.end = int(d.InputOffset())
		next.start = next.end - len(next.raw)
		if next.raw[0] != '"' {
			return
		}
		json.Unmarshal(next.raw, &next.name)
		items = append(items, next)
	}
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b item) int { return strings.Compare(a.name, b.name) })
	if len(slices.CompactFunc(slices.Clone(sorted), func(a, b item) bool { return a.name == b.name })) != len(sorted) {
		return
	}
	var output []byte
	last := 0
	for i, place := range items {
		output = append(append(output, list[last:place.start]...), sorted[i].raw...)
		last = place.end
	}
	copy(list, append(output, list[last:]...))
}
