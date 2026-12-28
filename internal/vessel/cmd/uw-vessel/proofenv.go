package main

import (
	"fmt"
	"os"
	"strings"
)

// ProofEnvPrefix names the proof build's settings (proof_on.go). A release build refuses to start
// when one is set rather than ignore it.
const ProofEnvPrefix = "UW_VESSEL_PROOF_"

func refuseProofEnv() error {
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, ProofEnvPrefix) {
			k, _, _ := strings.Cut(kv, "=")
			return fmt.Errorf("%s is set but this is not the proof build (build with the tag vesselproof)", k)
		}
	}
	return nil
}
