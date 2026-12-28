package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/selfdigest"
	"underswell/internal/storage"
	"underswell/internal/verifier"
)

// ComposeConfig is what the real composition needs besides the ports it builds itself.
type ComposeConfig struct {
	EnginePool *pgxpool.Pool // connected as uw_engine
	LedgerPool *pgxpool.Pool // connected as uw_ledger
	// EngineConn is the login of the uw_engine role the pool was made with. The engine lock opens its
	// own dedicated connection with it.
	EngineConn storage.Conn
	// Reads (uw_reader) and VerdictDB (uw_ledger) are the verifier's databases and the recovery's read
	// of verdicts.
	Reads     *storage.ReaderDB
	VerdictDB *storage.VerdictDB
	Checker   sandbox.MountChecker
	Log       io.Writer
	Runtime   Runtime
	// Product is the product the engine runs; only the binary (and the end-to-end suite, a composition
	// root too) names one.
	Product product.Product
	// Products is the set a task's product is selected from by its stored input; nil is {Product}. The
	// engine and the verifier get the same set.
	Products product.Set
	Stored   product.Set // Config.Stored

	// Dynamic is the dynamic sandbox (NewDynamic); nil keeps the fixed image for every task.
	Dynamic *Dynamic
	// DepsLock is the lock run and its commit helper of a dependency change (depslock_ports.go); the zero value, a server without the
	// dynamic sandbox, refuses a dependency change at create.
	DepsLock DepsLockPorts

	SandboxImage  string
	IdentityImage string
	ProxyImage    string
	Model         string
	MaxTurns      int
	Slots         int // the execution slots (--slots; lanes B): 0 is 1
	Instance      string
	// Extra is the extra runtime with its images; nil is none.
	Extra []RuntimeImages
	// LandingBackupDir is the directory of the landing backups (--landing-backup-dir); empty means none.
	LandingBackupDir string
	// RunTimeout and VerifyTimeout are the installation's (--run-timeout, --verify-timeout); zero keeps the engine's
	// 15 minutes.
	RunTimeout, VerifyTimeout time.Duration
	// Wake is the Planner sequencer's wake; nil wakes nothing.
	Wake func()
	// S2 is set by a process that serves an S2 project (--project-volume). Only such a process has a
	// target to read and to land on: Compose then wires the four landing ports, and its sandbox image
	// must be named by digest.
	S2 bool

	// Open is set by a process with --open-project.
	Open OpenRuntime

	// Optional. A nil Streamer is the real DockerLogs. The end-to-end tests wrap it to record
	// the stream and to inject an event at the port; Inspect lets them look into the live
	// sandbox once the run is judged.
	Streamer Streamer
	Inspect  func(ctx context.Context, sb *sandbox.Sandbox)
}

// Compose builds the engine of the real topology: the Docker CLI of the host, the real
// log follower, the storage roles of the engine and the ledger, and the sandbox engine.
// This is the only place the production ports are chosen; a nil pool is an error here.
func Compose(c ComposeConfig) (*Engine, error) {
	if c.EnginePool == nil {
		return nil, errors.New("engine: EnginePool is not set")
	}
	if c.LedgerPool == nil {
		return nil, errors.New("engine: LedgerPool is not set")
	}
	if c.Log == nil {
		return nil, errors.New("engine: Log is not set")
	}
	if c.Runtime == nil {
		return nil, errors.New("engine: Runtime is not set")
	}
	if c.EngineConn == (storage.Conn{}) {
		return nil, errors.New("engine: EngineConn is not set")
	}
	if c.Reads == nil {
		return nil, errors.New("engine: Reads is not set")
	}
	if c.S2 && !sandbox.ImageByDigest(c.SandboxImage) {
		return nil, errors.New("engine: an S2 process names its sandbox image by digest (name@sha256:<64 hex>)")
	}
	// The sandbox engine runs the image the server checked against the core image (the id of a mutable default image, B2a round 6).
	sandboxes, err := sandbox.NewEngine(sandbox.CLI{}, c.Checker, c.Dynamic.ExecImage(c.SandboxImage), c.Log)
	if err != nil {
		return nil, fmt.Errorf("engine: SandboxImage: %w", err)
	}
	var streamer Streamer = DockerLogs{}
	if c.Streamer != nil {
		streamer = c.Streamer
	}
	// The verifier sees the sandbox engine only as its verifier container (its own Containers port);
	// the core's kinds and the product's are its registered kinds. A set gate compares the re-run with
	// the digest the engine read once at its start, so the verifier asks the engine composed below for
	// it, never a configuration or a new read.
	var eng *Engine
	v, err := verifier.Compose(verifier.ComposeConfig{
		Reads: c.Reads, Verdicts: c.VerdictDB, Containers: sandboxes, Product: c.Product, Products: c.Products, Stored: c.Stored, CoreKinds: coreKinds, Log: c.Log,
		BinaryDigest: func() string { return eng.BinaryDigest() },
		Deps:         c.Dynamic.DepsCheckerOn(sandboxes),
		StartOpen:    startOpen(c.Open, sandboxes),
	})
	if err != nil {
		return nil, fmt.Errorf("engine: VerdictDB: %w", err)
	}
	store := storage.NewEngineStore(c.EnginePool)
	cfg := Config{
		Verifier: v, VerdictReads: c.Reads.SettledReader(),
		Docker: sandbox.CLI{}, Streamer: streamer, Inspect: c.Inspect,
		Store: store, Ledger: storage.NewLedgerWriter(c.LedgerPool), Reviews: storage.NewReviewArtifactWriter(c.LedgerPool),
		Exclusion: &storageExclusion{conn: c.EngineConn}, Attempts: store,
		Sandboxes: releasing(sandboxes, c.Open), Product: c.Product, Products: c.Products, Stored: c.Stored, Checker: c.Checker, Log: c.Log, Runtime: c.Runtime,
		IdentityImage: c.IdentityImage, ProxyImage: c.ProxyImage, Model: c.Model, MaxTurns: c.MaxTurns, Instance: c.Instance, Extra: c.Extra,
		SandboxImage: c.SandboxImage, Open: c.Open, SelfDigest: selfdigest.Read, Sequencer: Sequencer{PlanEntries: store, Wake: c.Wake},
		RunTimeout: c.RunTimeout, VerifyTimeout: c.VerifyTimeout, Slots: c.Slots, Dynamic: c.Dynamic, DepsLock: c.DepsLock,
	}
	if c.S2 {
		// The target reader and the project writer are the composed sandbox engine's single-use
		// containers; the result port is uw_ledger's.
		cfg.Targets = SandboxTargets{Reads: sandboxes, Instance: c.Instance}
		cfg.Lander = SandboxLander{Runs: sandboxes, Instance: c.Instance}
		cfg.Exporter = SandboxExporter{Runs: sandboxes, Instance: c.Instance} // the owner's export
		if c.LandingBackupDir != "" {
			cfg.Backups = ExportBackups{Dir: c.LandingBackupDir, Exporter: cfg.Exporter}
		}
		cfg.LandingReads = c.Reads.SettledReader()
		cfg.LandingResults = storage.NewLandingResultWriter(c.LedgerPool)
		// Lanes B: a rebuild replays a landing candidate at the new head (rebuild.go); only a process with a target has one.
		cfg.Rebuilds = Rebuilds{Store: store, Tasks: c.Reads.TaskReader(), Replays: sandboxes}
	}
	eng, err = New(cfg)
	return eng, err
}

// storageExclusion is the real Exclusion: storage.AcquireEngineLock on a dedicated connection
// that lives until Release (or until the process dies, which closes the connection).
type storageExclusion struct {
	conn storage.Conn
	lock *storage.EngineLock
}

func (x *storageExclusion) Acquire(ctx context.Context) error {
	l, err := storage.AcquireEngineLock(ctx, x.conn)
	if err != nil {
		return err
	}
	x.lock = l
	return nil
}

func (x *storageExclusion) Release(ctx context.Context) { x.lock.Release(ctx) }
