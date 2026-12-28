package prep

import (
	"errors"
	"fmt"
	"strings"
)

// parseTOML reads a lock file: a table is a map[string]any, an array of tables a []any of them. Every error names
// its line.
func parseTOML(s string) (map[string]any, error) {
	p, root := &toml{s: s}, map[string]any{}
	cur := root
	for {
		if p.blank(true); p.i >= len(p.s) {
			return root, nil
		}
		var err error
		if p.at('[') {
			cur, err = p.header(root)
		} else {
			err = p.keyval(cur)
		}
		if p.blank(false); err == nil && p.i < len(p.s) && !p.at(10) && !p.at(13) {
			err = errors.New("text after a value")
		}
		if err != nil {
			return nil, fmt.Errorf("toml line %d: %w", strings.Count(s[:min(p.i, len(s))], nl)+1, err)
		}
	}
}

// header reads [a.b] or [[a.b]] and gives the table it opens; a path through an array of tables goes into its last
// table, and [[a.b]] appends a table to the array a.b.
func (p *toml) header(root map[string]any) (map[string]any, error) {
	n := 1
	if strings.HasPrefix(p.s[p.i:], "[[") {
		n = 2
	}
	p.i += n
	ks, err := p.keys()
	if err != nil {
		return nil, err
	}
	if p.blank(false); !strings.HasPrefix(p.s[p.i:], "]]"[:n]) {
		return nil, errors.New("an unclosed table header")
	}
	p.i += n
	t := root
	for j, k := range ks {
		last, sub := j == len(ks)-1, map[string]any{}
		switch v := t[k].(type) {
		case nil:
			t[k] = sub
			if last && n == 2 {
				t[k] = []any{sub}
			}
		case map[string]any:
			if sub = v; last && n == 2 {
				return nil, errors.New("the table " + strings.Join(ks, ".") + " is not an array of tables")
			}
		case []any:
			ok := last && n == 2
			if ok {
				t[k] = append(v, sub)
			} else if len(v) > 0 && !last {
				sub, ok = v[len(v)-1].(map[string]any)
			}
			if !ok {
				return nil, errors.New("the table " + strings.Join(ks, ".") + " clashes with an array")
			}
		default:
			return nil, errors.New("the table " + strings.Join(ks, ".") + " clashes with a value")
		}
		t = sub
	}
	return t, nil
}
