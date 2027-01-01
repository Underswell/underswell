package server

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"underswell/internal/engine"
	"underswell/internal/models"
	"underswell/internal/sandbox"
	"underswell/internal/sourcedriver"
)

// Options are the parameters of the underswell binary. None of them is a secret: the four database
// passwords and the TOTP key are files.
type Options struct {
	OpenJob string // the open project that this process gets running, and nothing else
	// OpenSaid are the IDs of the messages that the job's words are made of, with commas.
	OpenSaid string
	// OpenFolder is the project's folder on the host, where what passes is committed.
	OpenFolder string

	Listen                                                                       string
	PGHost, PGDatabase                                                           string
	PGPort                                                                       int
	EnginePasswordFile, LedgerPasswordFile, ReaderPasswordFile, AuthPasswordFile string
	TOTPKeyFile                                                                  string
	ProjectName, ProjectDir, ProjectBaseCommit                                   string
	// ProjectVolume and ProjectRef together select the S2 project-volume source in place of
	// ProjectDir; both absent keep the host-directory path.
	ProjectVolume, ProjectRef                      string
	SandboxImage, IdentityImage, ProxyImage, Model string
	MaxTurns                                       int
	Slots                                          int // execution slots, 1 or 2 (lanes B)
	Instance                                       string
	LandingBackupDir                               string
	Runtime                                        engine.Runtime
	// CoreImage and DepsProxyImage turn the dynamic sandbox on: the shared core layer and the proxy a dependency
	// preparation reaches its package sources through, each by digest, both or neither. ToolchainPins is the
	// installation's overlay of the toolchain policy (it can only narrow it); empty: none.
	CoreImage, DepsProxyImage, ToolchainPins string
	// OpenProject is the name of the open project's image: tasks of the open workflow run in it.
	OpenProject string
	// GivenCPUs and GivenMemory are the limits the command line names, for the job of an open project.
	GivenCPUs, GivenMemory string
	// DynamicGo is --dynamic-go: the Go products run in the dynamic sandbox; false, the default, keeps them on the
	// server's image. It needs --core-image and --deps-proxy-image.
	DynamicGo bool
	// Extras are the release's runtimes beside Runtime, each with its two images by digest, in order.
	// Extras reads them. An array, so that Options stay comparable.
	ExtraRuntimes []engine.RuntimeImages
	// SignedIn are the providers with a sign-in record (--signed-in): nil when the flag is not given.
	SignedIn []string
	// VesselListen is the UW Vessel runner listener's loopback address; empty, the default, is off.
	VesselListen string
	// Limits, RunTimeout and VerifyTimeout are the installation's limits, start flags only; the zero value of each
	// is today's.
	Limits                    sandbox.Limits
	RunTimeout, VerifyTimeout time.Duration
	// EnableSwift is --enable-swift: false, the default, is today's server and every field below is zero.
	// RemoteVerifyLimit and RemoteVerifyQueue are its two remote verify bounds (section 2.6(4)), set only when it is on.
	EnableSwift                          bool
	RemoteVerifyLimit, RemoteVerifyQueue time.Duration
	// ConsoleBundleDir and ConsoleBundleDigest name the external console bundle: its directory and the build its
	// files must have to be served at /app/. Both empty, the default, is none.
	ConsoleBundleDir, ConsoleBundleDigest string

	// ScratchRaw is --sandbox-scratch-size as given, "" when the flag is absent (an absent flag is no opinion), and
	// ScratchBytes its value, zero when absent, which means the default of 8 GiB.
	ScratchRaw   string
	ScratchBytes int64

	// WizardOptions is the web setup wizard's composition (wizard_options.go).
	WizardOptions
}

var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ParseOptions reads the flags. An error never quotes a value.
func ParseOptions(args []string) (Options, error) {
	o := Options{}
	fs := flag.NewFlagSet("underswell", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Listen, "listen", "127.0.0.1:7421", "")
	fs.StringVar(&o.PGHost, "pg-host", "127.0.0.1", "")
	fs.IntVar(&o.PGPort, "pg-port", 5432, "")
	fs.StringVar(&o.PGDatabase, "pg-database", "underswell", "")
	fs.StringVar(&o.EnginePasswordFile, "pg-engine-password-file", "", "")
	fs.StringVar(&o.LedgerPasswordFile, "pg-ledger-password-file", "", "")
	fs.StringVar(&o.ReaderPasswordFile, "pg-reader-password-file", "", "")
	fs.StringVar(&o.AuthPasswordFile, "pg-auth-password-file", "", "")
	fs.StringVar(&o.TOTPKeyFile, "totp-key-file", "", "")
	fs.StringVar(&o.ProjectName, "project", "fixture-step1", "")
	fs.StringVar(&o.ProjectDir, "project-dir", "", "")
	fs.StringVar(&o.ProjectBaseCommit, "project-base-commit", "", "")
	fs.StringVar(&o.ProjectVolume, "project-volume", "", "")
	fs.StringVar(&o.ProjectRef, "project-ref", "", "")
	fs.StringVar(&o.SandboxImage, "sandbox-image", sandbox.ApprovedSandboxImage, "")
	fs.StringVar(&o.IdentityImage, "identity-image", "", "")
	fs.StringVar(&o.ProxyImage, "proxy-image", "", "")
	fs.StringVar(&o.Model, "model", "", "")
	fs.StringVar(&o.CoreImage, "core-image", "", "")
	fs.StringVar(&o.OpenProject, "open-project", "", "")
	fs.StringVar(&o.DepsProxyImage, "deps-proxy-image", "", "")
	fs.StringVar(&o.ToolchainPins, "toolchain-pins", "", "")
	runtime := fs.String("runtime", "claude", "")
	var extra, extraIdentity, extraProxy []string // the k-th of each is one runtime's
	// A group begun before the one before it is whole could give one runtime another's image.
	apart := false
	into := func(to *[]string) func(string) error {
		return func(v string) error {
			apart = apart || len(*to) > min(len(extra), len(extraIdentity), len(extraProxy))
			*to = append(*to, v)
			return nil
		}
	}
	signedIn := fs.String("signed-in", "", "")
	fs.Func("extra-runtime", "", into(&extra))
	fs.Func("extra-identity-image", "", into(&extraIdentity))
	fs.Func("extra-proxy-image", "", into(&extraProxy))
	fs.IntVar(&o.MaxTurns, "max-turns", 20, "")
	fs.IntVar(&o.Slots, "slots", 1, "")
	fs.StringVar(&o.Instance, "instance", "underswell", "")
	fs.StringVar(&o.LandingBackupDir, "landing-backup-dir", "", "")
	fs.StringVar(&o.VesselListen, "vessel-listen", "", "")
	fs.BoolVar(&o.EnableSwift, "enable-swift", false, "")
	fs.BoolVar(&o.DynamicGo, "dynamic-go", false, "")
	swift := swiftFlags{limit: fs.String("remote-verify-limit", "", ""), queue: fs.String("remote-verify-queue", "", "")}
	fs.StringVar(&o.ConsoleBundleDir, "console-bundle-dir", "", "")
	fs.StringVar(&o.ConsoleBundleDigest, "console-bundle-digest", "", "")
	scratch := fs.String("sandbox-scratch-size", "", "")
	wizardExpires := wizardFlagsOn(fs, &o.WizardOptions)
	fs.StringVar(&o.OpenJob, "open-job", "", "")
	fs.StringVar(&o.OpenSaid, "open-said", "", "")
	fs.StringVar(&o.OpenFolder, "open-folder", "", "")
	lim := limitFlags{fs.String("sandbox-cpus", "2.0", ""), fs.String("sandbox-memory", "2g", ""), fs.String("sandbox-tmp-size", "768m", ""),
		fs.String("tool-timeout", "0s", ""), fs.String("run-timeout", "15m", ""), fs.String("verify-timeout", "15m", "")}
	if err := fs.Parse(args); err != nil {
		// The flag package's error can quote a value; name only that the arguments are wrong.
		return Options{}, errors.New("unknown flag or bad flag value")
	}
	if fs.NArg() > 0 {
		return Options{}, errors.New("unexpected argument; a password is never given in argv")
	}
	if o.Wizard {
		if err := parseWizard(fs, o, &o.WizardOptions, *wizardExpires); err != nil {
			return Options{}, err
		}
		return o, nil
	}
	if err := refuseWizardFlags(fs); err != nil {
		return Options{}, err
	}
	rt, err := engine.RuntimeByName(*runtime)
	if err != nil {
		return Options{}, err
	}
	o.Runtime = rt
	if err := o.setExtras(extra, extraIdentity, extraProxy, *runtime, apart); err != nil {
		return Options{}, err
	}
	if err := o.setSignedIn(fs, *signedIn); err != nil {
		return Options{}, err
	}
	runtimeDefaults(fs, &o)
	if err := o.setLimits(lim); err != nil {
		return Options{}, err
	}
	if err := o.setScratch(*scratch); err != nil {
		return Options{}, err
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "sandbox-cpus":
			o.GivenCPUs = o.Limits.CPUs
		case "sandbox-memory":
			o.GivenMemory = o.Limits.Memory
		}
	})
	if o.OpenJob != "" {
		return o, o.openJobOptions(fs)
	}
	for _, f := range []struct{ name, value string }{
		{"--pg-engine-password-file", o.EnginePasswordFile}, {"--pg-ledger-password-file", o.LedgerPasswordFile},
		{"--pg-reader-password-file", o.ReaderPasswordFile}, {"--pg-auth-password-file", o.AuthPasswordFile},
		{"--totp-key-file", o.TOTPKeyFile}, {"--project-base-commit", o.ProjectBaseCommit},
	} {
		if f.value == "" {
			return Options{}, fmt.Errorf("%s is required", f.name)
		}
	}
	if err := o.checkDynamic(); err != nil {
		return Options{}, err
	}
	if err := o.checkSource(); err != nil {
		return Options{}, err
	}
	if err := o.checkConsoleBundle(); err != nil {
		return Options{}, err
	}
	switch {
	case !commitID.MatchString(o.ProjectBaseCommit):
		return Options{}, errors.New("--project-base-commit must be a full commit id")
	case checkMaxTurns(o.MaxTurns) != nil:
		return Options{}, checkMaxTurns(o.MaxTurns) // 1 to the engine's cap, at the start
	case checkSlots(o.Slots) != nil:
		return Options{}, checkSlots(o.Slots) // 1 or 2, at the start (lanes B)
	case !slices.Contains(unitModels(*runtime), o.Model): // the flag keeps the closed names
		// An unknown --model names the runtime's whole approved catalog. (checked)
		return Options{}, fmt.Errorf("--model must be one of %s", strings.Join(unitModels(*runtime), ", "))
	}
	fs.Visit(func(f *flag.Flag) {
		swift.limitGiven = swift.limitGiven || f.Name == "remote-verify-limit"
		swift.queueGiven = swift.queueGiven || f.Name == "remote-verify-queue"
	})
	if err := o.setSwift(swift); err != nil {
		return Options{}, err
	}
	return o, nil
}

// checkSource requires exactly one project source: --project-dir, or the S2 pair --project-volume and --project-ref,
// whose sandbox image is named by digest. Mixed or incomplete options fail here, at startup. An error never quotes a
// value. checkDynamic checks the dynamic sandbox's flags: the core image and the dependency proxy come together and by
// digest, and the overlay needs them, and a default image that is the core image needs the Go route (B2a): the core
// image has no Go or Rust toolchain, and no task of those products could start on it. An error never quotes a value.
func (o Options) checkDynamic() error {
	switch {
	case o.DynamicGo && (o.CoreImage == "" || o.DepsProxyImage == ""):
		return errors.New("--dynamic-go needs --core-image and --deps-proxy-image")
	case o.CoreImage == "" && o.DepsProxyImage == "" && o.ToolchainPins == "":
		return nil
	case o.CoreImage == "" || o.DepsProxyImage == "":
		return errors.New("--core-image and --deps-proxy-image go together, and --toolchain-pins needs both")
	case !sandbox.ImageByDigest(o.CoreImage) || !sandbox.ImageByDigest(o.DepsProxyImage):
		return errors.New("--core-image and --deps-proxy-image must name the images by digest (name@sha256:<64 hex>)")
	case engine.SameImageDigest(o.SandboxImage, o.CoreImage) && !o.DynamicGo:
		return errors.New("--sandbox-image naming the core image needs --dynamic-go: the core image has no Go or Rust toolchain")
	}
	return nil
}

func (o Options) checkSource() error {
	s2 := o.ProjectVolume != "" || o.ProjectRef != ""
	switch {
	case !s2 && o.ProjectDir == "":
		return errors.New("--project-dir is required, or --project-volume with --project-ref")
	case s2 && o.ProjectDir != "":
		return errors.New("--project-dir and --project-volume/--project-ref never mix")
	case s2 && (o.ProjectVolume == "" || o.ProjectRef == ""):
		return errors.New("--project-volume and --project-ref go together")
	case s2 && !sandbox.IsProjectVolume(o.ProjectVolume):
		return errors.New("--project-volume must be uw-project-<project-id>-repository")
	case s2 && !projectVolumeAllowed(o.ProjectVolume):
		// The production build refuses the throwaway prefix (volume_policy_off.go); the e2e build accepts
		// only it (volume_policy_e2e.go).
		return errors.New(projectVolumeRefusal)
	case s2 && !sourcedriver.ValidTargetRef(o.ProjectRef):
		return errors.New("--project-ref must be a full refs/heads/<branch> ref")
	case s2 && !sandbox.ImageByDigest(o.SandboxImage):
		// The S2 driver is in a sandbox image whose digest the owner approves by name. A tag can name an
		// image without the driver or an unapproved one.
		return errors.New("--sandbox-image must name the image by digest (name@sha256:<64 hex>) with --project-volume")
	}
	return nil
}

// webBuild is a console build as the status names it: sha256:<64 lowercase hex>.
var webBuild = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// checkConsoleBundle requires the two console bundle flags together, the directory absolute and clean, the digest a
// build. Whether the directory holds that build is read at the start, where a refused bundle leaves the embedded
// console in place. An error never quotes a value.
func (o Options) checkConsoleBundle() error {
	switch {
	case o.ConsoleBundleDir == "" && o.ConsoleBundleDigest == "":
		return nil
	case o.ConsoleBundleDir == "" || o.ConsoleBundleDigest == "":
		return errors.New("--console-bundle-dir and --console-bundle-digest go together")
	case !filepath.IsAbs(o.ConsoleBundleDir) || filepath.Clean(o.ConsoleBundleDir) != o.ConsoleBundleDir:
		return errors.New("--console-bundle-dir must be an absolute clean path")
	case !webBuild.MatchString(o.ConsoleBundleDigest):
		return errors.New("--console-bundle-digest must be sha256:<64 lowercase hex>")
	}
	return nil
}

// setExtras sets the extra runtimes: the three flags repeat in step, each runtime is claude, codex, opencode or
// copilot, not the primary and named once, and both of its images are named by digest (the form), never by a tag.
// An error never quotes a value.
func (o *Options) setExtras(names, identities, proxies []string, primary string, apart bool) error {
	if len(names)+len(identities)+len(proxies) == 0 {
		return nil
	}
	together := errors.New("--extra-runtime, --extra-identity-image and --extra-proxy-image go together")
	if apart || len(identities) != len(names) || len(proxies) != len(names) {
		return together
	}
	for i, name := range names {
		switch {
		case name == "" || identities[i] == "" || proxies[i] == "":
			return together
		case name == primary:
			return errors.New("--extra-runtime must differ from --runtime")
		case slices.Contains(names[:i], name):
			return errors.New("--extra-runtime names each runtime once")
		case !sandbox.ImageByDigest(identities[i]) || !sandbox.ImageByDigest(proxies[i]):
			return errors.New("--extra-identity-image and --extra-proxy-image must name the images by digest (name@sha256:<64 hex>)")
		}
		rt, err := engine.RuntimeByName(name)
		if err != nil {
			return errors.New("--extra-runtime must be claude, codex, opencode or copilot")
		}
		o.ExtraRuntimes = append(o.ExtraRuntimes, engine.RuntimeImages{Runtime: rt, IdentityImage: identities[i], ProxyImage: proxies[i]})
	}
	return nil
}

// setSignedIn sets SignedIn when --signed-in is given: claude, codex, opencode or copilot, each once, separated by
// commas; an empty value is nobody, never nil.
func (o *Options) setSignedIn(fs *flag.FlagSet, value string) error {
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "signed-in" })
	if !given {
		return nil
	}
	o.SignedIn = []string{}
	if value == "" {
		return nil
	}
	for _, name := range strings.Split(value, ",") {
		if _, err := engine.RuntimeByName(name); err != nil || name == "" || slices.Contains(o.SignedIn, name) {
			return errors.New("--signed-in names claude, codex, opencode or copilot, each once")
		}
		o.SignedIn = append(o.SignedIn, name)
	}
	return nil
}

// Extras are the configured runtimes beside Runtime, in order; nil is none.
func (o Options) Extras() []engine.RuntimeImages {
	if len(o.ExtraRuntimes) == 0 {
		return nil
	}
	return slices.Clone(o.ExtraRuntimes)
}

// runtimeDefaults fills omitted image and model flags from the runtime's defaults.
// An explicit flag wins, even an empty one.
func runtimeDefaults(fs *flag.FlagSet, o *Options) {
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	for _, d := range []struct {
		flag  string
		field *string
		value string
	}{
		{"identity-image", &o.IdentityImage, o.Runtime.IdentityImage()},
		{"proxy-image", &o.ProxyImage, o.Runtime.ProxyImage()},
		{"model", &o.Model, o.Runtime.Models()[0]},
	} {
		if !given[d.flag] {
			*d.field = d.value
		}
	}
}

// unitModels is the approved catalog the unit's --model is one of.
func unitModels(runtime string) []string {
	switch runtime {
	case "codex":
		return models.CodexProposed()
	case "opencode":
		return models.OpenCodeLadder()
	case "copilot":
		return models.CopilotLadder()
	}
	return models.Allowed()
}
