package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"io"
	"os"
	"time"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/runner"
)

// load parses --config and reads the configuration.
func load(fs *flag.FlagSet, args []string) (runner.Config, error) {
	path := fs.String("config", DefaultConfig, "the runner configuration file")
	if err := fs.Parse(args); err != nil {
		return runner.Config{}, err
	}
	return runner.LoadConfig(*path)
}

// open is a runner on cfg: its locked slot, its token from the unit's credentials directory and its
// client. The caller closes the store.
func open(cfg runner.Config, log io.Writer) (*runner.Runner, error) {
	if err := runner.CheckMount("/proc/self/mountinfo", cfg.Mount); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.StateDir(), 0o700); err != nil {
		return nil, err
	}
	token, err := runner.ReadToken(os.Getenv("CREDENTIALS_DIRECTORY"))
	if err != nil {
		return nil, err
	}
	s, err := record.Open(cfg.StateDir())
	if err != nil {
		return nil, err
	}
	return &runner.Runner{Cfg: cfg, Info: runner.Info{Version: fullVersion(), Commit: commit, BinarySHA256: selfSum()},
		Store: s, Client: runner.NewClient(cfg.ServerURL, token), Out: log, Now: time.Now,
		MountInfo: "/proc/self/mountinfo"}, nil
}

// selfSum is the sha256 of this binary's file.
func selfSum() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}
