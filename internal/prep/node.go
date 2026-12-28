package prep

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

// nodeInstall is the install command of each Node package manager: the locked set only, no install script (they
// would run project code while networked), and a flat node_modules, because the cache keeps no link (Finish): pnpm
// lays hoisted and copies, yarn berry uses the node-modules linker. pnpm and yarn run through corepack, at the
// version package.json's packageManager pins; npm is the image's own.
var nodeInstall = map[string]string{
	"npm":        "/usr/local/bin/npm ci --ignore-scripts --no-audit --no-fund",
	"pnpm":       "/usr/local/bin/corepack pnpm install --frozen-lockfile --ignore-scripts --config.package-import-method=copy --config.node-linker=hoisted --config.store-dir=/tmp/pnpm-store",
	"yarn":       "/usr/local/bin/corepack yarn install --frozen-lockfile --ignore-scripts --non-interactive",
	"yarn-berry": "/usr/local/bin/corepack yarn install --immutable --mode=skip-build",
}

// nodeCopy ends every Node script: node_modules is copied when the install made a directory of it, nothing is copied when it
// made none (Dirs lays it empty), and a file or link at that name is an error.
const nodeCopy = " && if [ -d node_modules ] && [ ! -L node_modules ]; then cp -R node_modules /out/node_modules; " +
	"elif [ -e node_modules ] || [ -L node_modules ]; then echo node_modules is not a directory >&2; exit 1; fi"

// nodeHosts are the registries the install may reach: npm's, and the yarn hosts of its lock files and of corepack.
var nodeHosts = map[string][]string{
	"npm":        {"registry.npmjs.org:443"},
	"pnpm":       {"registry.npmjs.org:443"},
	"yarn":       {"registry.npmjs.org:443", "registry.yarnpkg.com:443"},
	"yarn-berry": {"registry.npmjs.org:443", "registry.yarnpkg.com:443", "repo.yarnpkg.com:443"},
}

// Node is the recipe of a Node project at the repository root: NodeIn with no root and no workspace file.
func Node(tool, npmrc string) (Recipe, bool) { return NodeIn("", tool, npmrc, "") }

// nodeRoot is a directory of the work copy a Node recipe installs in: plain names, never a dot or a link.
var nodeRoot = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]*(/[A-Za-z0-9][A-Za-z0-9_-]*)*$")

// NodeIn is the recipe of a Node project whose install directory is root of the work copy ("" or web), tool is npm, pnpm,
// yarn or yarn-berry (toolchain.DetectNode), npmrc the project's allowed settings (NpmConfig) and workspace the pnpm
// workspace file PnpmWorkspace gave, which only pnpm takes. It installs in that directory, then copies node_modules to
// /out. Nothing but the preparation's own .npmrc and workspace file is read: the repository's registries, tokens and
// scripts are not. The root and both files enter the recipe's version, so that they enter the key. An unknown tool or
// root has no recipe.
func NodeIn(root, tool, npmrc, workspace string) (Recipe, bool) {
	script, ok := nodeInstall[tool]
	if !ok || root != "" && !nodeRoot.MatchString(root) || workspace != "" && tool != "pnpm" {
		return Recipe{}, false
	}
	version, dir := "node-"+tool+"-1", work
	if root != "" {
		version, dir = version+"@"+root, work+"/"+root
		script = "cd " + dir + " && " + script
	}
	r := Recipe{Hosts: nodeHosts[tool], Keep: []string{"node_modules"}, Dirs: []string{"node_modules"},
		Argv: []string{"/bin/sh", "-c", script + nodeCopy},
		Env: []string{"HOME=/tmp", viaProxy, "npm_config_https_proxy=http://proxy:3128", "npm_config_cache=/tmp/npm-cache",
			"npm_config_update_notifier=false", "COREPACK_HOME=/tmp/corepack", "COREPACK_ENABLE_DOWNLOAD_PROMPT=0",
			"YARN_CACHE_FOLDER=/tmp/yarn-cache", "YARN_ENABLE_SCRIPTS=false", "YARN_ENABLE_TELEMETRY=false",
			"YARN_ENABLE_GLOBAL_CACHE=false", "YARN_NODE_LINKER=node-modules", "YARN_HTTPS_PROXY=http://proxy:3128"}}
	if npmrc != "" {
		sum := sha256.Sum256([]byte(npmrc))
		version += "+" + hex.EncodeToString(sum[:4])
		r.Files = append(r.Files, BundleFile{dir + "/.npmrc", npmrc})
	}
	if workspace != "" {
		sum := sha256.Sum256([]byte(workspace))
		version += "+ws" + hex.EncodeToString(sum[:4])
		r.Files = append(r.Files, BundleFile{dir + "/pnpm-workspace.yaml", workspace})
	}
	r.Version = version
	return r, true
}
