package installcli

import "strings"

// limitPairs are the composition's limit placeholders and the recorded values; with no record the limits lines
// are left out, so no value is needed.
func limitPairs(record string) []string {
	var pairs []string
	for _, pair := range strings.Split(record, ",") {
		if k, v, ok := strings.Cut(pair, "="); ok {
			pairs = append(pairs, "@L_"+strings.ToUpper(k)+"@", v)
		}
	}
	return pairs
}
