package prep

import (
	"errors"
	"strconv"
	"strings"
)

// value reads one value; arrays may span lines.
func (p *toml) value() (any, error) {
	p.blank(false)
	switch {
	case p.at('"') || p.at(39):
		return p.str()
	case p.at('['):
		var a []any
		for p.i++; ; {
			if p.blank(true); p.at(']') {
				p.i++
				return a, nil
			}
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			a = append(a, v)
			if p.blank(true); p.at(',') {
				p.i++
			} else if !p.at(']') {
				return nil, errors.New("an array without a comma or a closing bracket")
			}
		}
	case p.at('{'):
		t := map[string]any{}
		for p.i++; ; p.i++ {
			if p.blank(false); p.at('}') && len(t) == 0 {
				p.i++
				return t, nil
			}
			if err := p.keyval(t); err != nil {
				return nil, err
			}
			if p.blank(false); p.at('}') {
				p.i++
				return t, nil
			} else if !p.at(',') {
				return nil, errors.New("an inline table without a comma or a closing brace")
			}
		}
	}
	j := p.i
	for j < len(p.s) && !strings.ContainsRune(",]} #"+string(rune(9))+string(rune(10))+string(rune(13)), rune(p.s[j])) {
		j++
	}
	w := p.s[p.i:j]
	p.i = j
	if n, err := strconv.ParseInt(w, 10, 64); err == nil {
		return n, nil
	}
	if w == "true" || w == "false" {
		return w == "true", nil
	}
	if w == "" {
		return nil, errors.New("no value")
	}
	return w, nil
}

// keyval reads key = value into t; a key given twice, or a dotted key through a value, is refused.
func (p *toml) keyval(t map[string]any) error {
	ks, err := p.keys()
	if err != nil {
		return err
	}
	if p.blank(false); !p.at('=') {
		return errors.New("a key without =")
	}
	p.i++
	v, err := p.value()
	if err != nil {
		return err
	}
	for _, k := range ks[:len(ks)-1] {
		sub, ok := t[k].(map[string]any)
		if !ok && t[k] != nil {
			return errors.New("the key " + k + " is not a table")
		} else if !ok {
			sub = map[string]any{}
			t[k] = sub
		}
		t = sub
	}
	k := ks[len(ks)-1]
	if _, twice := t[k]; twice {
		return errors.New("the key " + k + " is given twice")
	}
	t[k] = v
	return nil
}
