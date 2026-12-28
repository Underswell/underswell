package evidence

import (
	"errors"
	"strings"
)

// DecodeDependencyPreparation decodes a payload of exactly the nineteen keys, its hashes and digests well formed, its
// names present, each denied host counted at least once, and nothing negative.
func DecodeDependencyPreparation(payload []byte) (DependencyPreparation, error) {
	var p DependencyPreparation
	k, f := p.pairs()
	if err := object(payload, k, f...); err != nil {
		return DependencyPreparation{}, errors.New("the dependency-preparation payload: " + err.Error())
	}
	hex := func(s string) bool { return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == "" }
	ok := hex(p.Key) && (p.ToolSHA256 == "" || hex(p.ToolSHA256)) && digestForm.MatchString(p.ContentDigest) &&
		digestForm.MatchString(p.ArtifactDigest) && p.Volume != "" && p.Ecosystem != "" && p.BuildTool != "" && p.Recipe != "" &&
		p.Artifacts >= 0 && p.SizeBytes >= 0 && p.Seconds >= 0
	for host, n := range p.Denied {
		ok = ok && host != "" && n >= 1
	}
	if !ok {
		return DependencyPreparation{}, errors.New("the dependency-preparation payload holds an empty, malformed or negative value")
	}
	return p, nil
}
