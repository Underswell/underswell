package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// parseSysvListing reads the output of ipcs -a. It is strict: every section is a header with the known
// leading columns followed by its title (macOS prints the header first), each of the three sections
// appears exactly once, and every other line must be a row inside a section whose kind is the
// section's own. An object (its kind and ID) is listed once: a repeat, with whatever owner and creator,
// cannot be attributed. Anything else is an error, so a listing that cannot be attributed or is
// incomplete is never used.
func parseSysvListing(text string) ([]sysvRow, error) {
	var rows []sysvRow
	seen := map[string]bool{}
	listed := map[sysvObject]bool{}
	pending := false
	section := ""
	for _, line := range strings.Split(text, sysvLF) {
		fields := strings.Fields(line)
		switch {
		case len(fields) == 0:
		case sysvTitle(line):
			title := strings.TrimSpace(line)
			if !slices.Contains(sysvSections, title) {
				break
			}
			if !pending {
				return nil, fmt.Errorf("ipcs section %q has no header", title)
			}
			if seen[title] {
				return nil, fmt.Errorf("ipcs section %q is listed twice", title)
			}
			seen[title], pending, section = true, false, title
		case fields[0] == "T":
			if len(fields) < len(sysvHeader) || strings.Join(fields[:len(sysvHeader)], " ") != strings.Join(sysvHeader, " ") {
				return nil, fmt.Errorf("ipcs header is not the known layout: %q", line)
			}
			if pending {
				return nil, fmt.Errorf("ipcs header follows a header with no section: %q", line)
			}
			pending, section = true, ""
		default:
			row, err := parseSysvRow(fields)
			if err != nil {
				return nil, fmt.Errorf("ipcs line %q: %w", line, err)
			}
			if kind, ok := sysvKinds[section]; !ok || row.object.kind != kind {
				return nil, fmt.Errorf("ipcs row of kind %c is outside a section of its kind (%q): %q", row.object.kind, section, line)
			}
			identity := row.object
			if listed[identity] {
				return nil, fmt.Errorf("ipcs lists %c %d more than once: its owner and creator are not unique", identity.kind, identity.id)
			}
			listed[identity] = true
			rows = append(rows, row)
		}
	}
	if pending {
		return nil, fmt.Errorf("ipcs header without a section at the end")
	}
	for _, title := range sysvSections {
		if !seen[title] {
			return nil, fmt.Errorf("ipcs printed no %q section", title)
		}
	}
	return rows, nil
}

// heldBy selects the objects the account holds: it is the owner or the creator, by name or by number.
func heldBy(rows []sysvRow, name string, uid uint32) []sysvObject {
	number := strconv.FormatUint(uint64(uid), 10)
	var held []sysvObject
	for _, row := range rows {
		for _, who := range []string{row.owner, row.creator} {
			if who == name || who == number {
				held = append(held, row.object)
				break
			}
		}
	}
	return held
}
