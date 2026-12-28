package prep

import (
	"errors"
	"strconv"
	"strings"
)

// toml reads the TOML of Python lock files (uv.lock, poetry.lock, pdm.lock): tables and arrays of tables, dotted and
// quoted keys, basic and literal strings, integers, booleans, arrays and inline tables (locktomlval.go and
// locktomldoc.go). Multi-line strings are refused; another bare value (a date) is kept as its text.
type toml struct {
	s string
	i int
}

const bs = 92 // the backslash

// keyBytes are the bytes of a bare key.
const keyBytes = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

// blank skips spaces, tabs and comments, and newlines too when lines is set.
func (p *toml) blank(lines bool) {
	for p.i < len(p.s) {
		switch c := p.s[p.i]; {
		case c == ' ' || c == 9 || lines && (c == 10 || c == 13):
			p.i++
		case c == '#':
			for p.i < len(p.s) && p.s[p.i] != 10 {
				p.i++
			}
		default:
			return
		}
	}
}

func (p *toml) at(c byte) bool { return p.i < len(p.s) && p.s[p.i] == c }

// str reads a basic or a literal string.
func (p *toml) str() (string, error) {
	q := p.s[p.i]
	if strings.HasPrefix(p.s[p.i:], strings.Repeat(string(q), 3)) {
		return "", errors.New("a multi-line string")
	}
	var b strings.Builder
	for p.i++; p.i < len(p.s) && p.s[p.i] != 10; p.i++ {
		c := p.s[p.i]
		switch {
		case c == q:
			p.i++
			return b.String(), nil
		case c == bs && q == '"' && p.i+1 < len(p.s):
			p.i++
			e, n := p.s[p.i], map[byte]int{'u': 4, 'U': 8}[p.s[p.i]]
			if r, ok := map[byte]byte{'n': 10, 't': 9, 'r': 13, '"': '"', bs: bs}[e]; ok {
				b.WriteByte(r)
			} else if v, err := strconv.ParseUint(p.s[p.i+1:min(p.i+1+n, len(p.s))], 16, 32); n > 0 && err == nil {
				b.WriteRune(rune(v))
				p.i += n
			} else {
				return "", errors.New("an unknown escape")
			}
		default:
			b.WriteByte(c)
		}
	}
	return "", errors.New("an unterminated string")
}

// keys reads a dotted key of bare parts (letters, digits, - and _) and quoted parts.
func (p *toml) keys() ([]string, error) {
	var ks []string
	for {
		p.blank(false)
		k, j := "", p.i
		if p.at('"') || p.at(39) {
			s, err := p.str()
			if err != nil {
				return nil, err
			}
			k = s
		} else {
			for j < len(p.s) && strings.IndexByte(keyBytes, p.s[j]) >= 0 {
				j++
			}
			if k, p.i = p.s[p.i:j], j; k == "" {
				return nil, errors.New("no key")
			}
		}
		ks = append(ks, k)
		if p.blank(false); !p.at('.') {
			return ks, nil
		}
		p.i++
	}
}
