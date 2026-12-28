//go:build !vesselproof

package main

import "underswell/internal/vessel/runner"

// The release build has no proof seam (proof_on.go): no hold, no dropped answer, no changed input,
// no failed cgroup read.
const (
	proofSuffix = ""
	proofNote   = ""
)

func proofHooks(stateDir string) (runner.Hooks, error) { return runner.Hooks{}, refuseProofEnv() }

func proofCgroup(path string) string { return path }
