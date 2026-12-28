package verifier

import (
	"errors"
	"fmt"

	"underswell/internal/evidence"
	"underswell/internal/storage"
)

// toolchainRecord is what a dynamic attempt recorded of its toolchain: the resolution and the preparation, with the digests of
// their entries.
type toolchainRecord struct {
	res            evidence.ToolchainResolution
	dep            evidence.DependencyPreparation
	resSum, depSum string
}

// recordOf is the attempt's toolchain record: ok is false when it recorded neither entry (a static attempt); when it
// recorded either, it must hold exactly one resolution and one preparation, each with the digest of its entry made
// again from its payload, naming the same ecosystem, build tool and version.
func recordOf(recs []storage.LedgerRecord) (rec toolchainRecord, ok bool, err error) {
	var nres, ndep int
	for _, r := range recs {
		if r.Kind != evidence.KindToolchainResolution && r.Kind != evidence.KindDependencyPreparation {
			continue
		}
		en, err := evidence.NewEntry(r.Kind, r.Subject, r.Payload)
		if err != nil || en.Digest != r.Digest {
			return rec, false, fmt.Errorf("the %s entry does not match its digest", r.Kind)
		}
		if r.Kind == evidence.KindToolchainResolution {
			nres++
			rec.resSum = r.Digest
			rec.res, err = evidence.DecodeToolchainResolution(r.Payload)
		} else {
			ndep++
			rec.depSum = r.Digest
			rec.dep, err = evidence.DecodeDependencyPreparation(r.Payload)
		}
		if err != nil {
			return rec, false, fmt.Errorf("the %s entry does not decode: %w", r.Kind, err)
		}
	}
	switch {
	case nres == 0 && ndep == 0:
		return rec, false, nil
	case nres > 1:
		return rec, false, errors.New("the attempt has more than one toolchain-resolution entry")
	case ndep > 1:
		return rec, false, errors.New("the attempt has more than one dependency-preparation entry")
	case nres == 0:
		return rec, false, errors.New("the attempt recorded a dependency preparation and no toolchain resolution")
	case ndep == 0:
		return rec, false, errors.New("the attempt recorded a toolchain resolution and no dependency preparation")
	case rec.res.Ecosystem != rec.dep.Ecosystem || rec.res.BuildTool != rec.dep.BuildTool || rec.res.BuildToolVersion != rec.dep.BuildToolVersion:
		return rec, false, errors.New("the toolchain resolution and the dependency preparation of the attempt are not the same toolchain")
	}
	return rec, true, nil
}
