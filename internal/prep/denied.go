package prep

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"underswell/internal/proxy"
)

// Denied counts, per host:port, the connections the deps proxy denied during a preparation, from its decision log
// (one JSON decision per line). They are recorded in the preparation's entry and are not fatal by themselves: Maven
// and NuGet succeed with denied side requests.
func Denied(log []byte) (map[string]int, error) {
	denied := map[string]int{}
	s := bufio.NewScanner(bytes.NewReader(log))
	for n := 1; s.Scan(); n++ {
		var d proxy.Decision
		if err := json.Unmarshal(s.Bytes(), &d); err != nil || d.Target == "" || d.Decision != "allow" && d.Decision != "deny" {
			return nil, fmt.Errorf("prep: proxy decision line %d does not decode", n)
		}
		if d.Decision == "deny" {
			denied[d.Target]++
		}
	}
	if s.Err() != nil {
		return nil, errors.New("prep: the proxy decision log: " + s.Err().Error())
	}
	return denied, nil
}

// DeniedNote is the part of a failed preparation's diagnostic that names the denied hosts, the most denied first.
func DeniedNote(denied map[string]int) string {
	if len(denied) == 0 {
		return ""
	}
	hosts := slices.SortedFunc(maps.Keys(denied), func(a, b string) int {
		if denied[a] != denied[b] {
			return denied[b] - denied[a]
		}
		return strings.Compare(a, b)
	})
	for i, h := range hosts {
		hosts[i] = fmt.Sprintf("%s (%d)", h, denied[h])
	}
	return "the deps proxy denied " + strings.Join(hosts, ", ") + "; a host the build needs must be a public registry of its ecosystem or a defined package source"
}
