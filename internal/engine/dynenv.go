package engine

import (
	"context"
	"io"
	"strings"
	"sync"
	"time"

	"underswell/internal/evidence"
	"underswell/internal/prep"
	"underswell/internal/sandbox"
	"underswell/internal/toolchain"
	"underswell/internal/toolimage"
)

// ToolsStep puts a build tool's distribution in the shared tools volume at tools/<tool>/<version> and gives the
// archive's sha256 for the record. Its network is the tools proxy; the engine only calls it. wrapperSum is the
// project's distributionSha256Sum when its wrapper declares one, else "": it is checked, never required.
type ToolsStep interface {
	Ensure(ctx context.Context, d toolchain.Dist, wrapperSum string) (string, error)
}

// Excluder gives the packages a project's owner excluded from its Python preparation and their revision id.
type Excluder interface {
	Excluded(ctx context.Context, project string) (int64, []string, error)
}

// Reuse finds the dependency-preparation entry already recorded for a project's key, whose cache volume is the
// project's own, so that no phase and no later task prepares twice. The engine checks the volume before it uses it.
type Reuse interface {
	Prepared(ctx context.Context, project, key string) (evidence.DependencyPreparation, bool, error)
}

// Dynamic is the dynamic sandbox's side of an engine (Config.Dynamic): its policy, the approved core image, its ports.
// A nil Dynamic keeps the fixed image of the server for every task, as before.
type Dynamic struct {
	Policy     *toolchain.Policy
	CoreID     string
	ProxyImage string
	Docker     sandbox.Docker
	Trees      TreeReader
	Tools      ToolsStep
	Excluded   Excluder
	Reuse      Reuse
	Trust      Trusts
	Limits     sandbox.Limits
	Timeout    time.Duration
	// ProjectOf names the project of a stored task, for a task the API continues without its project (nil: none).
	ProjectOf func(ctx context.Context, taskID string) (string, error)

	// Log gets one line when a recorded cache volume fails its check and is left as it is (nil: none).
	Log io.Writer
	// Instance is the installation's --instance: it labels every cache volume and is required to reuse one.
	Instance string
	// Go is --dynamic-go: go and rust products run in the dynamic sandbox too; false, the default, keeps them on the
	// server's image and the server behaves as it did before the flag.
	Go bool
	// CoreRef is the core image as the server was given it (--core-image, by digest): a server whose default image slot is that same image
	// has none of the toolchains a task that started on the fixed image ran on ("" when not known).
	CoreRef string
	// DefaultID is the image id the daemon holds for the server's default image, whatever form names it (a tag, an image
	// id, a digest reference); "" when the server did not resolve it. A default image whose id is CoreID is the core
	// image.
	DefaultID string

	mu      sync.Mutex
	done    map[string]evidence.DependencyPreparation // this process's preparations by project and key: checked again before each use
	flights map[string]*flight                        // the preparations in progress by project and key: a second caller waits for the first

	// compose, prepare and recheck are the real ones unless a caller swaps them.
	compose func(context.Context, toolimage.Request) (toolimage.Composed, error)
	prepare func(context.Context, prep.Run) (prep.Outcome, error)
	recheck func(ctx context.Context, rec evidence.DependencyPreparation, run prep.Run) error
	onWait  func() // a hook: called when a caller is about to wait for another's preparation
}

// flight is one preparation in progress: its key's other callers wait on done.
type flight struct{ done chan struct{} }

// DynEnv is what a task's attempts run in: the composed image, the cache volume and the tool, and the two entries
// appended before the pin. Notices are the resolution's, for the console's task context.
type DynEnv struct {
	Image, Volume, Key string
	ToolDir            string
	Ecosystem, Tool    string
	Entries            []evidence.Entry
	Notices            []string
}

// DynRefusal is a named refusal of the dynamic path: the diagnostic names its stage and its class.
type DynRefusal struct{ Diagnostics []prep.Diagnostic }

func (r *DynRefusal) Error() string {
	var s []string
	for _, d := range r.Diagnostics {
		s = append(s, d.Name+": "+d.Text)
	}
	return "engine: " + strings.Join(s, "; ")
}
