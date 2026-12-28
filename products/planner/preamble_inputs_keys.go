package planner

import (
	"reflect"
	"strings"
)

// inputLanguageKey is the key the lander forms of ExpectedFiles add: each embeds tdd.ExpectedFiles and has a Language field with no json tag.
const inputLanguageKey = "language"

// inputKeys are the keys the real decoder reads for the fields of a struct, in field order: the json tag's name, else the lower-case field name.
func inputKeys(typ reflect.Type) []string {
	var keys []string
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" {
			name = strings.ToLower(f.Name)
		}
		keys = append(keys, name)
	}
	return keys
}

// keyList is the keys written as 'a', 'b' and 'c'.
func keyList(keys []string) string {
	q := make([]string, len(keys))
	for i, k := range keys {
		q[i] = "'" + k + "'"
	}
	if len(q) < 2 {
		return strings.Join(q, "")
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

// keyRules is one clause for each key, in order, joined by semicolons: the key, then its rule from rules. A key with no rule gets a
// clause that says so (preamble_inputs_rules_test.go refuses that state), and the language rule lists the languages given.
func keyRules(keys []string, rules map[string]string, languages string) string {
	clauses := make([]string, len(keys))
	for i, k := range keys {
		rule, ok := rules[k]
		if !ok {
			rule = "is described by the task"
		}
		clauses[i] = "'" + k + "' " + strings.ReplaceAll(rule, "@LANGUAGES@", languages)
	}
	return strings.Join(clauses, "; ")
}
