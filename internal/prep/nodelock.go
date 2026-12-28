package prep

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

// LockRefusal is a refusal of the lock run or of its answer. Code is one of tool, root, settings, read, too-large, empty, invalid:
// the closed list.
type LockRefusal struct{ Code, Why string }

func (e *LockRefusal) Error() string { return "prep: lock run refused (" + e.Code + "): " + e.Why }

// NpmRefusedExit is the status the lock recipe ends with when npm itself exited with a status from 1 to 125: the one sign of npm's refusal.
// A signal, 126 and 127, a failed copy of the lock (1) and uw-prep's own failures (2) keep their own status.
const NpmRefusedExit = 97

// nodeLockScript regenerates package-lock.json from package.json and the old lock: it resolves, installs nothing and
// runs no script of the project, then hands the lock alone to /out. A failed npm stops the chain, so no lock is handed
// over.
const nodeLockScript = "/usr/local/bin/npm install --package-lock-only --ignore-scripts --no-audit --no-fund; s=$?; " +
	"if [ $s -ne 0 ]; then if [ $s -lt 126 ]; then exit 97; fi; exit $s; fi; cp package-lock.json /out/package-lock.json"

// NodeLock is the recipe of the one lock run of a dependency change, in the repository root (root is ""): npm only (pnpm, Yarn and
// any other tool are refused by name), with npmrc as NpmConfig rendered it (any other text is refused, so that no setting but
// its three booleans reaches the run). It reaches registry.npmjs.org only and keeps package-lock.json only.
func NodeLock(root, tool, npmrc string) (Recipe, error) {
	clean, _ := NpmConfig(npmrc)
	switch {
	case tool == "pnpm" || tool == "yarn" || tool == "yarn-berry":
		return Recipe{}, &LockRefusal{"tool", tool + " is refused by name: the lock run takes npm only"}
	case tool != "npm":
		return Recipe{}, &LockRefusal{"tool", "the lock run takes npm only, not " + strconv.Quote(tool)}
	case root != "":
		return Recipe{}, &LockRefusal{"root", "the lock run takes the repository root only, not " + strconv.Quote(root)}
	case clean != npmrc:
		return Recipe{}, &LockRefusal{"settings", "the settings are not the output of NpmConfig"}
	}
	r := Recipe{Version: "node-npm-lock-1", Hosts: []string{"registry.npmjs.org:443"}, Keep: []string{"package-lock.json"},
		Argv: []string{"/bin/sh", "-c", nodeLockScript},
		Env: []string{"HOME=/tmp", viaProxy, "npm_config_https_proxy=http://proxy:3128", "npm_config_cache=/tmp/npm-cache",
			"npm_config_update_notifier=false", "npm_config_ignore_scripts=true"}}
	if npmrc != "" {
		sum := sha256.Sum256([]byte(npmrc))
		r.Version += "+" + hex.EncodeToString(sum[:4])
		r.Files = []BundleFile{{work + "/.npmrc", npmrc}}
	}
	return r, nil
}
