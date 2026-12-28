package openimage

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	testPlace     = regexp.MustCompile(`"\{(?:file|name)\}"|'\{(?:file|name)\}'|\{(?:file|name)\}`)
	quotedSpecial = strings.NewReplacer(`\`, `\\`, "$", `\$`, "`", "\\`", `"`, `\"`)
	document      = regexp.MustCompile(`(^|[^<])<<[^<]`) // "<<<" gives one word and begins none
	plainValue    = regexp.MustCompile(`^[A-Za-z0-9_./:-]+$`)
)

// OneTest puts the test into the command test_one. A name is a model's text, so one that is more than a word is quoted.
func OneTest(command, file, name string) string {
	out, done := "", 0
	for _, at := range testPlace.FindAllStringIndex(command, -1) {
		key, value := command[at[0]:at[1]], name
		if strings.Contains(key, "{file}") {
			value = file
		}
		switch {
		case plainValue.MatchString(value):
			value = strings.NewReplacer("{file}", value, "{name}", value).Replace(key)
		case key[0] == '{':
			value = written(value, command[:at[0]])
		case key[0] == '"' && inSingle(command[:at[0]]): // these marks are text of the single quotes
			value = `"` + strings.ReplaceAll(value, "'", `'\''`) + `"`
		default:
			value = written(value, "")
		}
		out, done = out+command[done:at[0]]+value, at[1]
	}
	return out + command[done:]
}

// written is the value for its place in a shell command, after before. In quotes that opened in the same word it is
// written for these, at the start of a line of a document as it is; everywhere else it gets quotes of its own.
func written(value, before string) string {
	start := strings.LastIndex(before, "\n") + 1
	if start > 0 && start == len(before) && document.MatchString(before) && !strings.HasSuffix(before, "\\\n") {
		return value
	}
	in, word := byte(0), ""
	for i := start; i < len(before); i++ {
		switch c := before[i]; {
		case c == '\\' && in != '\'':
			i++
		case c == in:
			in = 0
		case in == 0 && (c == '"' || c == '\''):
			in, word = c, before[i:]
		}
	}
	single := strings.ReplaceAll(value, "'", `'\''`)
	switch open := !strings.ContainsAny(word, " \t$`"); {
	case open && in == '\'' || inSingle(before):
		return single
	case open && in == '"':
		return quotedSpecial.Replace(value)
	}
	return "'" + single + "'"
}

// unsure is what can make the quotes of a command more than a count: a second line, a substitution, $'..', ${..:-"..."}.
// It is so in plain text too, 'cost$': such a command stays as it was.
var unsure = regexp.MustCompile("[\n`]|\\$([('\"]|{[^}]*['\"])")

// inSingle tells that before ends inside single quotes, whatever words they hold already. It is false where that is not sure.
func inSingle(before string) bool {
	in := byte(0)
	for i := 0; i < len(before); i++ {
		switch c := before[i]; {
		case c == '\\' && in != '\'':
			i++
		case c == in:
			in = 0
		case in == 0 && (c == '"' || c == '\''):
			in = c
		}
	}
	return in == '\'' && !unsure.MatchString(before)
}

// specNumber is what minitest, of Ruby, puts before the words of a spec in its reports, from 0001 on; 2024 is a year.
var specNumber = regexp.MustCompile(`^test_0[0-9]{3}_`)

// unwritten says that the name is a number of minitest's and words, and that the file does not have it: no task will
// name the test so. A method of that name is written there.
func (d Docker) unwritten(ctx context.Context, container, file, name string) bool {
	if filepath.Ext(file) != ".rb" || !specNumber.MatchString(name) {
		return false
	}
	_, err := d.Exec(ctx, container, "timeout 20 grep -qF -- "+written(name, "")+" "+written(file, ""))
	return err != nil
}

// parameters is a title with the values of a case that runs once for each: adds_n[USD], adds(int)[1], Adds(a: 1).
var parameters = regexp.MustCompile(`^([^\s\[(]+)[\[(].*[\])]$`)

// Matching are the cases that are the test by name. A name with a class takes that class alone, from a border on. Of
// several, those of its own file are taken alone; other says that this file has cases and none has a name without class.
func Matching(cases []Case, file, name string) (found []Case, other bool) {
	plain := func(s string) string { return strings.ReplaceAll(strings.TrimSuffix(s, "()"), "::", ".") }
	want, classed := plain(name), false
	match := func(c Case, title string) bool {
		if !strings.ContainsAny(want, "[(") {
			title = parameters.ReplaceAllString(title, "$1")
		}
		title = plain(title)
		before, in := strings.CutSuffix(plain(c.Class)+"."+title, want)
		in = in && len(want) > len(title) && (before == "" || strings.ContainsRune(".#/ ", rune(before[len(before)-1])))
		classed = classed || in
		return in || title == want || strings.HasSuffix(title, "."+want) || strings.Contains(want, " ") && strings.HasSuffix(title, " "+want)
	}
	for _, c := range cases {
		if match(c, c.Name) {
			found = append(found, c)
		}
	}
	named, own := len(Own(cases, file)) > 0, Own(found, file, cases...)
	if filepath.Ext(file) == ".rb" && len(own) == 0 && (named || len(found) == 0) { // minitest writes a number before the words
		for _, c := range cases {
			if match(c, specNumber.ReplaceAllString(c.Name, "")) {
				found = append(found, c)
			}
		}
		own = Own(found, file, cases...)
	}
	if len(own) > 0 {
		return own, false
	}
	return found, !classed && named
}
