package prep

import (
	"errors"

	"underswell/internal/hostarch"
)

// markerHolds says whether the marker of a requirement holds for the sandbox at python. An error is ambiguity.
func markerHolds(marker, python string) (bool, error) {
	return markerHoldsOn(hostarch.Here, marker, python)
}

func markerHoldsOn(arch hostarch.Arch, marker, python string) (bool, error) {
	toks, err := markerTokens(marker)
	if err != nil {
		return false, err
	}
	p := &markerParser{arch: arch, toks: toks, python: python}
	v := p.or()
	if p.err == nil && p.i < len(p.toks) {
		p.err = errors.New("the marker has more after its end: " + quoted(p.toks[p.i].s))
	}
	return v, p.err
}

type markerParser struct {
	arch   hostarch.Arch
	toks   []markerTok
	i      int
	python string
	err    error
}

func (p *markerParser) fail(s string) bool {
	if p.err == nil {
		p.err = errors.New(s)
	}
	return false
}

func (p *markerParser) peek(kind byte, s string) bool {
	return p.i < len(p.toks) && p.toks[p.i].kind == kind && (s == "" || p.toks[p.i].s == s)
}

func (p *markerParser) or() bool {
	v := p.and()
	for p.err == nil && p.peek('w', "or") {
		p.i++
		w := p.and()
		v = v || w
	}
	return v
}

func (p *markerParser) and() bool {
	v := p.atom()
	for p.err == nil && p.peek('w', "and") {
		p.i++
		w := p.atom()
		v = v && w
	}
	return v
}

func (p *markerParser) atom() bool {
	if p.peek('(', "") {
		p.i++
		v := p.or()
		if p.err == nil && !p.peek(')', "") {
			return p.fail("the marker has a parenthesis that does not close")
		}
		p.i++
		return v
	}
	l, lv := p.operand()
	op := ""
	switch {
	case p.err != nil:
		return false
	case p.peek('o', ""):
		op, p.i = p.toks[p.i].s, p.i+1
	case p.peek('w', "in"):
		op, p.i = "in", p.i+1
	case p.peek('w', "not") && p.i+1 < len(p.toks) && p.toks[p.i+1].s == "in":
		op, p.i = "not in", p.i+2
	default:
		return p.fail("the marker has a comparison with no operator")
	}
	r, rv := p.operand()
	if p.err != nil {
		return false
	}
	ok, err := compareMarker(op, l, r, lv || rv)
	if err != nil {
		return p.fail(err.Error())
	}
	return ok
}

// operand is a quoted string or a variable of the sandbox, and whether it is a version.
func (p *markerParser) operand() (string, bool) {
	switch {
	case p.peek('s', ""):
		p.i++
		return p.toks[p.i-1].s, false
	case p.peek('w', ""):
		p.i++
		v, isV, err := markerValue(p.arch, p.toks[p.i-1].s, p.python)
		if err != nil {
			p.fail(err.Error())
		}
		return v, isV
	}
	p.fail("the marker has a comparison that lacks a value")
	return "", false
}
