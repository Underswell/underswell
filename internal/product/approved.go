package product

import (
	"slices"
	"strings"
	"time"

	"underswell/internal/hostarch"
	"underswell/internal/sandbox"
)

// Command is a sandbox command the owner approved by name.
//
// Timeout and OutputCap are the owner's bounds of a command a product names as its start step: the
// engine runs the command under them and a product cannot change them. They are zero for a command
// whose bounds belong to the product's tool (the observer); such a command cannot be a start step.
// The owner file products/approved-commands.tsv has only the name and the argv, so the bounds are
// written here beside the argv with the decision that gave them.
type Command struct {
	Name      string
	Argv      []string
	Timeout   time.Duration
	OutputCap int // bytes kept of each of stdout and stderr
}

// approved is the code's registry of the owner's approved commands. It must equal, entry for
// entry, the owner file products/approved-commands.tsv (this package checks it). A new entry comes
// only with a numbered decision of the owner, which adds it to that file first.
var approved = []Command{
	{Name: "observer", Argv: []string{"/usr/local/bin/uw-test-observer", "gotest", "-C", ".", "--copy-to=/tmp/uw-src", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=test:5", "/usr/local/go/bin/go", "test", "-json", "-count=1", "./..."}},
	// Exactly these five words, Timeout 30 s and 1 MiB per stream; a copy that times out, exits
	// non-zero or is truncated is a failed start.
	{Name: "module-seed", Argv: []string{"cp", "-R", "-T", "/opt/uw/modseed", "/tmp/gopath"}, Timeout: 30 * time.Second, OutputCap: 1048576},
	// d1-start is a candidate admission so that the D1 image can be measured by M3 in stage 4. It is one
	// word, the command the image installs, with the bounds of proposal 7.4 that 2026-11-20-056 item 1
	// accepted as the M3 candidate: Timeout 100 s and 4096 bytes per stream. It is not production
	// approval: the command, its bounds, the image and its digest are approved by name only after M3,
	// and no production Product selects it.
	{Name: "d1-start", Argv: []string{"/usr/local/bin/uw-d1-start"}, Timeout: 100 * time.Second, OutputCap: 4096},
	// observer-angular runs the Vitest driver of the Angular image in web/ and writes the stream the
	// observer parses. Its bounds belong to the observer tool, as observer's do, so Timeout and
	// OutputCap are 0; no Product selects it until M3.
	{Name: "observer-angular", Argv: []string{"/usr/local/bin/uw-test-observer", "vitest", "-C", ".", "--copy-to=/tmp/uw-src", "--report=/tmp/uw-vitest-report.json", "--run-dir=web", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=test:8", "/usr/local/bin/node", "/node_modules/vitest/vitest.mjs", "run", "--configLoader", "runner", "--reporter=json", "--outputFile=/tmp/uw-vitest-report.json", "--update=none"}},
	// The Java profile's driver on the project's Maven build in a copy under /tmp. Its bounds belong to the observer
	// tool: Timeout and OutputCap are 0.
	{Name: "observer-java", Argv: []string{"/usr/local/bin/uw-test-observer", "surefire-java", "-C", ".", "--copy-to=/tmp/uw-src", "--reports-glob=target/surefire-reports/TEST-*.xml", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=test:16", "/usr/bin/env", "JAVA_HOME=/opt/uw/jdk", "MAVEN_OPTS=-Xmx512m", "/opt/uw/maven/bin/mvn", "--offline", "--batch-mode", "--no-transfer-progress", "-Duser.home=/tmp", "-Dmaven.repo.local=/tmp/m2", "-Dmaven.repo.local.tail=/opt/uw/m2", "-Dmaven.test.failure.ignore=true", "-Drat.skip=true", "-Dlicense.skip=true", "-Dspotless.check.skip=true", "-Dcheckstyle.skip=true", "test"}},
	// The Rust profile's driver on the project's cargo build and the C# profile's driver on a copy under /tmp (section
	// 3.2), the words of the image dry run. Their bounds belong to the observer tool: Timeout and OutputCap are 0. The
	// Rust build step runs cargo with RUSTC_WRAPPER, CARGO_BUILD_RUSTC_WRAPPER and RUSTC_WORKSPACE_WRAPPER empty, so a
	// rustc wrapper that the project's Cargo configuration names (a cache such as sccache, absent from the image) is not
	// used. Each libtest binary runs with RUSTC_BOOTSTRAP=-1, not 1: libtest still accepts its JSON format, and a rustc
	// that it runs prints the stable diagnostics; a cargo that it runs (trybuild) gets /usr/bin/env as its three wrappers,
	// a pass-through, because the driver takes no empty --run-env value.
	{Name: "observer-rust", Argv: []string{"/usr/local/bin/uw-test-observer", "libtest", "-C", ".", "--copy-to=/tmp/uw-src", "--run-env=RUSTC_BOOTSTRAP=-1", "--run-env=RUSTC_WRAPPER=/usr/bin/env", "--run-env=CARGO_BUILD_RUSTC_WRAPPER=/usr/bin/env", "--run-env=RUSTC_WORKSPACE_WRAPPER=/usr/bin/env", "--run-env=LD_LIBRARY_PATH=/opt/uw/rust/lib/rustlib/x86_64-unknown-linux-gnu/lib", "--run-env=PATH=/opt/uw/rust/bin:/usr/bin:/bin", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=build:17", "/usr/bin/env", "PATH=/opt/uw/rust/bin:/usr/bin:/bin", "CARGO_HOME=/tmp/cargo-home", "CARGO_TARGET_DIR=/tmp/uw-target", "RUSTC_WRAPPER=", "CARGO_BUILD_RUSTC_WRAPPER=", "RUSTC_WORKSPACE_WRAPPER=", "/opt/uw/rust/bin/cargo", "test", "--no-run", "--message-format=json", "--offline", "--locked", "--config", "source.crates-io.replace-with=\"vendored\"", "--config", "source.vendored.directory=\"/opt/uw/vendor\""}},
	{Name: "observer-csharp", Argv: []string{"/usr/local/bin/uw-test-observer", "trx", "-C", ".", "--copy-to=/tmp/uw-src", "--reports-glob=/tmp/uw-trx/uw_*.trx", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=build:12", "/usr/bin/env", "DOTNET_CLI_HOME=/tmp", "DOTNET_NOLOGO=1", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "NUGET_PACKAGES=/tmp/nuget", "MSBUILDDISABLENODEREUSE=1", "DOTNET_SYSTEM_GLOBALIZATION_INVARIANT=1", "/opt/uw/dotnet/dotnet", "build", "-p:RestoreSources=/opt/uw/nuget-feed", "-p:NuGetAudit=false", "-nodeReuse:false", "--step=test:14", "/usr/bin/env", "DOTNET_CLI_HOME=/tmp", "DOTNET_NOLOGO=1", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "NUGET_PACKAGES=/tmp/nuget", "MSBUILDDISABLENODEREUSE=1", "DOTNET_SYSTEM_GLOBALIZATION_INVARIANT=1", "/opt/uw/dotnet/dotnet", "test", "--no-build", "--logger", "trx;LogFilePrefix=uw", "--results-directory", "/tmp/uw-trx"}},
	// The Kotlin profile's driver on a copy under /tmp (Kotlin on Maven), the Python profile's on the project (section
	// 3.4) and the React profile's on a copy (section 3.5), the words of the image dry run. Their bounds belong to the
	// observer tool: Timeout and OutputCap are 0. Vitest runs with --update=none (observer-angular above and
	// observer-react), so a missing or changed snapshot fails instead of being written; pytest keeps its cache plugin with
	// its cache directory in /tmp, outside the copy, so a project's --ff, --lf, --nf or --sw is a known option and the
	// project is not written. The copy's src/ is on the import path, and pytest loads the installed plugins except random
	// order: conftest.py of the start tree can already load any plugin, and no phase of a task may change it or a
	// requirement file.
	{Name: "observer-kotlin", Argv: []string{"/usr/local/bin/uw-test-observer", "surefire-kotlin", "-C", ".", "--copy-to=/tmp/uw-src", "--reports-glob=target/surefire-reports/TEST-*.xml", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=test:16", "/usr/bin/env", "JAVA_HOME=/opt/uw/jdk", "MAVEN_OPTS=-Xmx512m", "/opt/uw/maven/bin/mvn", "--offline", "--batch-mode", "--no-transfer-progress", "-Duser.home=/tmp", "-Dmaven.repo.local=/tmp/m2", "-Dmaven.repo.local.tail=/opt/uw/m2", "-Dmaven.test.failure.ignore=true", "-Drat.skip=true", "-Dlicense.skip=true", "-Dspotless.check.skip=true", "-Dcheckstyle.skip=true", "test"}},
	{Name: "observer-python", Argv: []string{"/usr/local/bin/uw-test-observer", "pytest", "-C", ".", "--copy-to=/tmp/uw-src", "--report=/tmp/uw-pytest.xml", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=test:15", "/usr/bin/env", "PYTHONPATH=/opt/uw/pylib:/tmp/uw-src/src", "PYTHONDONTWRITEBYTECODE=1", "PYTHONHASHSEED=0", "/usr/bin/python3", "-m", "pytest", "-p", "no:randomly", "-o", "cache_dir=/tmp/uw-pytest-cache", "-o", "junit_family=xunit1", "--junitxml=/tmp/uw-pytest.xml", "-q"}},
	{Name: "observer-react", Argv: []string{"/usr/local/bin/uw-test-observer", "vitest", "-C", ".", "--copy-to=/tmp/uw-src", "--report=/tmp/uw-vitest-report.json", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=test:8", "/usr/local/bin/node", "/node_modules/vitest/vitest.mjs", "run", "--configLoader", "runner", "--reporter=json", "--outputFile=/tmp/uw-vitest-report.json", "--update=none", "--step=typecheck:5", "/usr/local/bin/node", "/node_modules/typescript/bin/tsc", "--noEmit", "-p", ".", "--step=build:7", "/usr/local/bin/node", "/node_modules/vite/bin/vite.js", "build", "--configLoader", "runner", "--outDir", "/tmp/uw-react-dist"}},
	// The Planner's reader of the plan files, read only, to stdout; tar is in every approved image (the start tree read
	// runs it). Its bounds belong to the Planner's tool: Timeout and OutputCap are 0.
	{Name: "plan-files", Argv: []string{"tar", "-c", "-f", "-", "-C", "/work", "--ignore-failed-read", "plans", "products/owner-paths.txt", "docs/decisions"}},
	{Name: "observer-java-gradle", Argv: []string{"/usr/local/bin/uw-test-observer", "surefire-java", "-C", ".", "--copy-to=/tmp/uw-src", "--reports-glob=build/test-results/test/TEST-*.xml", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=test:12", "/usr/bin/env", "JAVA_HOME=/opt/uw/jdk", "GRADLE_USER_HOME=/tmp/uw-gh", "GRADLE_RO_DEP_CACHE=/opt/uw/gradle-ro", "/opt/uw/gradle/bin/gradle", "--offline", "--no-daemon", "--no-configuration-cache", "--console=plain", "--continue", "-Dorg.gradle.java.installations.auto-download=false", "test"}},
	{Name: "observer-kotlin-gradle", Argv: []string{"/usr/local/bin/uw-test-observer", "surefire-kotlin", "-C", ".", "--copy-to=/tmp/uw-src", "--reports-glob=build/test-results/test/TEST-*.xml", "--step=gitinit:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "init", "-q", "--step=gitadd:6", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "/usr/bin/git", "add", "-A", "--step=gitcommit:15", "/usr/bin/env", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=uw", "GIT_AUTHOR_EMAIL=uw@uw.invalid", "GIT_AUTHOR_DATE=1970-01-01T00:00:00Z", "GIT_COMMITTER_NAME=uw", "GIT_COMMITTER_EMAIL=uw@uw.invalid", "GIT_COMMITTER_DATE=1970-01-01T00:00:00Z", "/usr/bin/git", "commit", "-q", "--no-verify", "-m", "candidate", "--step=test:13", "/usr/bin/env", "JAVA_HOME=/opt/uw/jdk", "GRADLE_USER_HOME=/tmp/uw-gh", "GRADLE_RO_DEP_CACHE=/opt/uw/gradle-ro", "/opt/uw/gradle/bin/gradle", "--offline", "--no-daemon", "--no-configuration-cache", "--console=plain", "--continue", "-Dorg.gradle.java.installations.auto-download=false", "-Pkotlin.compiler.execution.strategy=in-process", "test"}},
}

// Approved is a copy of the registry, in order.
func Approved() []Command {
	out := make([]Command, len(approved))
	for i, c := range approved {
		out[i] = c
		out[i].Argv = slices.Clone(c.Argv)
	}
	return out
}

func approvedArgv(name string) ([]string, bool) {
	c, ok := approvedCommand(name)
	return c.Argv, ok
}

// approvedCommand is the registry's entry named name; its Argv is the registry's own slice, so
// a caller that keeps it clones it.
func approvedCommand(name string) (Command, bool) {
	for _, c := range approved {
		if c.Name == name {
			return c, true
		}
	}
	return Command{}, false
}

// On arm64 observer-rust differs from the owner's file only in the folder of Rust's libraries.
func init() {
	rust, _ := approvedCommand("observer-rust")
	copy(rust.Argv, rustFolderOn(hostarch.Here, rust.Argv))
}

// rustFolderOn is observer-rust's argv on arch.
func rustFolderOn(arch hostarch.Arch, argv []string) []string {
	out := slices.Clone(argv)
	for i, w := range out {
		out[i] = strings.Replace(w, "/x86_64-unknown-linux-gnu/", "/"+arch.Machine+"-unknown-linux-gnu/", 1)
	}
	return out
}

// observer-react-node: the React observer on prepared dependencies (the dynamic sandbox), whose image holds the running
// release's observer. It runs in the Node root (toolchain.NodeRoot); observer-react stays for the pinned images.
func init() {
	react, _ := approvedCommand("observer-react")
	argv := slices.Clone(react.Argv)
	argv = slices.Insert(argv, slices.Index(argv, "--step=gitinit:6"), "--run-dir=@node")
	argv = anyVitestVersion(argv)
	approved = append(approved, Command{Name: "observer-react-node", Argv: argv})
}

// observer-angular-node: as observer-react-node, for Angular: in web/ when no folder has package.json and a lock file.
// Its last group is what a project that angular.json gives to the Angular CLI runs in place of the runner step.
func init() {
	angular, _ := approvedCommand("observer-angular")
	argv := slices.Clone(angular.Argv)
	argv[slices.Index(argv, "--run-dir=web")] = "--run-dir=@node,web"
	argv = anyVitestVersion(argv)
	argv = append(argv, "--step-ng=test:10", "/usr/bin/env", "CI=1", "NG_CLI_ANALYTICS=false", "/usr/local/bin/node",
		"/node_modules/@angular/cli/bin/ng.js", "test", "--watch=false", "--progress=false", "--reporters=json", "--output-file=/tmp/uw-vitest-report.json")
	approved = append(approved, Command{Name: "observer-angular-node", Argv: argv})
}

// anyVitestVersion is argv for the Vitest and Vite a project brings. The runner step runs with CI=1, so a project
// without its own update setting writes no snapshot on any version (--update=none is Vitest 4's alone; the driver
// refuses a run that wrote one), and with --allowOnly, which keeps .only as it is without CI. There is no
// --configLoader word: the driver makes the folder Vite's default loader writes to.
func anyVitestVersion(argv []string) []string {
	at := slices.Index(argv, "--configLoader")
	head := at - 4 // the step header, then node, vitest.mjs and run
	// The header keeps its word count: env and CI=1 come in, --configLoader runner goes out.
	words := []string{argv[head], "/usr/bin/env", "CI=1"}
	words = append(words, argv[head+1:at]...)
	words = append(words, "--allowOnly")
	words = append(words, argv[at+2:at+4]...)
	out := slices.Concat(argv[:head], words, argv[at+5:])
	if build := slices.Index(out, "--step=build:7"); build >= 0 {
		out[build] = "--step=build:5"
		loader := build + slices.Index(out[build:], "--configLoader")
		out = slices.Delete(out, loader, loader+2)
	}
	return out
}

// observer-csharp-pk: observer-csharp plus three MSBuild properties, and without
// DOTNET_SYSTEM_GLOBALIZATION_INVARIANT: its image is the SDK image, which holds ICU.
func init() {
	const hook = "-p:CustomAfterMicrosoftCommonTargets=/usr/local/share/uw/net4x.targets"
	c, _ := approvedCommand("observer-csharp")
	var argv []string
	for _, w := range c.Argv {
		switch w {
		case "--step=build:12":
			w = "--step=build:13"
		case "--step=test:14": // one word more, one fewer
			w = "--step=test:14"
		case "DOTNET_SYSTEM_GLOBALIZATION_INVARIANT=1":
			continue
		}
		argv = append(argv, w)
		switch w {
		case "-p:RestoreSources=/opt/uw/nuget-feed":
			argv = append(argv, "-p:RestoreAdditionalProjectFallbackFolders=/opt/uw/nuget-pk", hook)
		case "--no-build":
			argv = append(argv, hook)
		}
	}
	approved = append(approved, Command{Name: "observer-csharp-pk", Argv: argv})
	// The open mode's judge, in the project's own image; it takes no argument.
	approved = append(approved, Command{Name: "observer-open", Argv: []string{sandbox.OpenBinDir + "/uw-open-judge"}})
}
