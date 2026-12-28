package prep

// GoMod is the Go recipe (with the module-seed layout instead of the draft's file proxy, so that the approved observer
// and its start step stay unchanged): go mod download of exactly the modules go.sum names, into a GOPATH at
// /out/modseed, which the sandbox mounts at /opt/uw/modseed (the module cache pkg/mod stays below it; Dirs makes sure
// it is there). GOFLAGS=-mod=readonly and GOSUMDB=off leave go.sum the only source of truth, which leaves
// proxy.golang.org the one host; go itself still writes a missing go.mod line into go.sum and takes a module whose zip
// line is missing, so the plan checks the lock before any download (GoSumCheck) and uw-prep checks it after (Check
// "go", GoVerifyIn). Every setting that could add a host, a private module path, a version control fetch or a cache
// outside /out is fixed here: nothing of the repository's configuration is read (GOENV=off, GOWORK=off, no go.work or
// vendor input). -modcacherw keeps the cache removable.
func GoMod() Recipe {
	return Recipe{Version: "gomod-3", Hosts: []string{"proxy.golang.org:443"}, Keep: []string{"modseed/pkg/mod"}, Dirs: []string{"modseed/pkg/mod"}, Check: "go",
		Argv: []string{"/usr/local/go/bin/go", "mod", "download"},
		Env: []string{"HOME=/tmp", "GOTOOLCHAIN=local", "GOWORK=off", "GOENV=off", "CGO_ENABLED=0", "GOFLAGS=-mod=readonly -modcacherw",
			"GOPATH=/out/modseed", "GOMODCACHE=/out/modseed/pkg/mod", "GOCACHE=/tmp/gocache", "GOPROXY=https://proxy.golang.org", "GOSUMDB=off",
			"GONOSUMDB=", "GONOPROXY=", "GOPRIVATE=", "GOINSECURE=", "GOVCS=*:off", "PATH=/usr/local/go/bin:/usr/bin:/bin", viaProxy}}
}
