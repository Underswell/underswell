package tdd

import (
	"fmt"
	"strings"

	"underswell/internal/evidence"
	"underswell/internal/product"
)

// GateDepsFiles is the React lander's set gate of a dependency change (slice 5).
const GateDepsFiles = "deps-files"

// DepsFilesGate judges a dependency change from the attempt's settled ledger (depsReasons): it passes any attempt whose brief
// gave expected files, a set it cannot read fails, naming why.
func DepsFilesGate() product.SetGate {
	return product.SetGate{Name: GateDepsFiles, Judge: func(f product.SetFacts) product.Judgment {
		rs, err := depsReasons(*reactDepsLock(), f.Phase.Records)
		if err != nil {
			return product.Judgment{Reason: "settled set: " + err.Error()}
		}
		return product.Judgment{Passed: len(rs) == 0, Reason: strings.Join(rs, "; ")}
	}}
}

// depsReasons is why the attempt is no valid dependency change of dl: nothing for an attempt whose brief gave expected files. The brief
// and both manifests are read through the wire check first (a field spelled twice, a missing or non-boolean given are refused).
// Otherwise the ledger holds exactly one dependency-lock entry and both manifests, only the manifests the entry names and the lock
// file differ between them, each a regular file (mode 100644 or 100755, never a link), every manifest of the entry is in the final tree,
// and the final lock file is the entry's (its sha256). The attempt holds exactly one entry of the dependency-lock kind, under any subject.
func depsReasons(dl product.DepsLock, recs []product.Record) ([]string, error) {
	rec, err := product.One(recs, KindExpectedFiles, SubjectExpectedFiles)
	if err != nil {
		return nil, err
	}
	if err := wireBrief(rec.Payload); err != nil {
		return nil, err
	}
	b, err := DecodeExpectedBrief(rec.Payload)
	if err != nil || b.Given {
		return nil, err
	}
	if err := dl.Validate(); err != nil {
		return nil, err
	}
	rec, err = product.One(recs, evidence.KindDependencyLock, evidence.SubjectDependencyLock)
	if err != nil {
		return nil, err
	}
	n := 0
	for _, r := range recs {
		if r.Kind == evidence.KindDependencyLock {
			n++
		}
	}
	if n != 1 {
		return nil, fmt.Errorf("%d %s entries in the attempt, not one", n, evidence.KindDependencyLock)
	}
	lock, err := evidence.DecodeDependencyLock(rec.Payload)
	if err != nil {
		return nil, err
	}
	var m [2]map[string]ManifestEntry
	for i, s := range []string{SubjectStartManifest, SubjectManifest} {
		if rec, err = product.One(recs, KindProtectedTests, s); err != nil {
			return nil, err
		}
		if err := wireManifest(rec.Payload); err != nil {
			return nil, err
		}
		pt, err := DecodeManifest(rec.Payload)
		if err != nil {
			return nil, err
		}
		m[i] = map[string]ManifestEntry{}
		for _, e := range pt.Entries {
			m[i][e.Path] = e
		}
	}
	return depsFileReasons(dl, lock, m[0], m[1]), nil
}
