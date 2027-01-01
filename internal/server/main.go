package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"underswell/internal/api"
	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/engine"
	"underswell/internal/newer"
	"underswell/internal/openimage"
	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/sequencer"
	"underswell/internal/storage"
	"underswell/internal/webui"
)

// closeGrace is how long shutdown waits for HTTP requests and for the engine's attempt in flight
// (its teardown and settlement) before the process ends and gives up the lock with it. 4 minutes:
// one full verifier re-run (173 s) with margin.
const closeGrace = 4 * time.Minute

// Run is the one process of step 1: it listens on loopback, connects the four logins, starts the
// engine (lock, then recovery), serves the route table until ctx ends, then stops HTTP, cancels the
// runs and closes the engine. ps is the product set the engine runs; the binary chooses it.
func Run(ctx context.Context, o Options, ps product.Set, out io.Writer) (err error) {
	if o.Wizard {
		return runWizard(ctx, o, out)
	}
	if o.OpenJob != "" {
		return openJob(ctx, o, openimage.Docker{}, out)
	}
	ps = withOpen(o, ps)
	if len(ps) == 0 {
		return errors.New("server: the product set is empty")
	}
	ln, err := authweb.Listen(o.Listen)
	if err != nil {
		return err
	}
	defer ln.Close()

	pools := map[string]*pgxpool.Pool{}
	defer func() {
		for _, p := range pools {
			p.Close()
		}
	}()
	conns := map[string]storage.Conn{}
	for _, l := range []struct{ role, file string }{
		{storage.RoleEngine, o.EnginePasswordFile}, {storage.RoleLedger, o.LedgerPasswordFile},
		{storage.RoleReader, o.ReaderPasswordFile}, {storage.RoleAuth, o.AuthPasswordFile},
	} {
		c, err := o.conn(l.role, l.file)
		if err != nil {
			return err
		}
		conns[l.role] = c
	}
	for role, c := range conns {
		p, err := storage.Connect(ctx, c, storage.SchemaName)
		if err != nil {
			return err
		}
		pools[role] = p
	}

	if err := sandbox.Configure(o.startLimits()); err != nil { // before the engine
		return err
	}
	log := slog.New(slog.NewTextHandler(out, nil))
	checker, err := sandbox.NewMountChecker()
	if err != nil {
		return err
	}
	reads, err := storage.NewReaderDB(ctx, pools[storage.RoleReader])
	if err != nil {
		return err
	}
	// The current model assignment must fit the unit before the engine starts; A4c: on the runtimes of
	// this release.
	if err := checkStartAssignment(ctx, reads.SettledReader(), ps.AssignmentKeys(), startRuntimes(o.RuntimeNames(), o.SignedIn)...); err != nil {
		return err
	}
	verdictDB, err := storage.NewVerdictDB(ctx, pools[storage.RoleLedger])
	if err != nil {
		return err
	}
	decisionDB, err := storage.NewDecisionDB(ctx, pools[storage.RoleLedger])
	if err != nil {
		return err
	}
	scratch := &ScratchSetting{}
	dynamic, err := dynamicSandbox(ctx, o, checker, out, reads.SettledReader()) // Nil unless the installation names the core image
	if err != nil {
		return err
	}
	depsLock, err := dynamicDepsPorts(o, dynamic, checker, out) // slice 5: the zero ports unless there is a dynamic sandbox
	if err != nil {
		return err
	}
	var seq *sequencer.Sequencer        // the Planner sequencer, made before the engine starts
	var madeBosun atomic.Pointer[bosun] // made after the engine's start; wake is nil-safe
	eng, err := engine.Compose(engineConfig(o, engine.ComposeConfig{
		EnginePool: pools[storage.RoleEngine], LedgerPool: pools[storage.RoleLedger], EngineConn: conns[storage.RoleEngine],
		Reads: reads, VerdictDB: verdictDB, Checker: checker, Log: out, Product: ps[0], Products: ps, Stored: openProducts, Dynamic: dynamic, DepsLock: depsLock, Open: openRuntime(o),
		Wake: func() {
			seq.Wake()
			madeBosun.Load().wake()
		},
	}))
	if err != nil {
		return err
	}
	seq, err = sequencer.New(sequencer.Config{
		Store: storage.NewEngineStore(pools[storage.RoleEngine]), Reads: reads.SettledReader(), Engine: eng,
		Project: engine.Submission{Project: o.ProjectName, ProjectDir: o.ProjectDir, ProjectVolume: o.ProjectVolume, TargetRef: o.ProjectRef},
		PlanOf:  sequencer.PlanOfSet(ps), Log: out, Slots: o.Slots, // lanes B: the sequencer fills the engine's slots
	})
	if err != nil {
		return err
	}
	runs, cancelRuns := context.WithCancel(context.WithoutCancel(ctx))
	waitBosun := func() {} // Bosun ends with the runs and is waited for before the engine and the pools close
	waitProofs := func() {}
	defer func() {
		cancelRuns()
		waitBosun()
		waitProofs()
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeGrace)
		defer cancel()
		if cerr := eng.Close(cctx); cerr != nil && err == nil {
			err = cerr
		}
	}()
	// Every runtime's images and session volume are on the daemon before the sequencer and the engine
	// start (lock, recovery).
	if err := eng.CheckRuntimes(ctx); err != nil {
		return err
	}
	go seq.Run(runs)
	if err := eng.Start(ctx); err != nil {
		return err
	}
	// The start flag against the stored sandbox settings, once this process holds the engine lock (Start took it): a
	// second process the lock refuses stores no revision.
	settings, err := applyScratchFlag(ctx, reads.SettledReader(), storage.NewSandboxSettingsWriterOf(decisionDB), o)
	if err != nil {
		return err
	}
	scratch.Replace(settings.ScratchBytes)
	prover, waitProofs := startProofs(ctx, runs, storage.NewModelListWriterOf(decisionDB),
		engine.DeskAgent{Engine: eng, Instance: o.Instance, Image: dynamic.ExecImage(o.SandboxImage)}, actsOf(pools[storage.RoleAuth]), log)

	svc, err := auth.New(auth.Config{Store: storage.NewAuthStore(pools[storage.RoleAuth]), Key: auth.FileKey(o.TOTPKeyFile), Clock: time.Now})
	if err != nil {
		return err
	}
	vessel, err := vesselJobs(o, pools[storage.RoleEngine], reads, checker, ps)
	if err != nil {
		return err
	}
	contacts := vesselContacts(o)
	projects := openWeb(o, runs, log)
	companion, err := bosunServer{o: o, runs: runs, reads: reads, ledger: decisionDB, engine: pools[storage.RoleEngine],
		auth: pools[storage.RoleAuth], eng: eng, dynamic: dynamic, checker: checker, products: ps, projects: projects, log: log, out: out}.make()
	if err != nil {
		return err
	}
	madeBosun.Store(companion)
	webui.Use(consoleBundle(o, log)) // before serving
	newer.Start(runs, log)
	addr := ln.Addr().String()
	srcCheck := sourceChecker(o, storage.NewAuthStore(pools[storage.RoleAuth]), sourceSecretsDir)
	desk, err := newMail(storage.NewAuthStore(pools[storage.RoleAuth]), auth.FileKey(o.TOTPKeyFile), "http://"+addr, log)
	if err != nil {
		return err
	}
	h, err := newServed(storage.NewAuthStore(pools[storage.RoleAuth]), sourceSecretsDir, Config{
		Engine: eng, Auth: svc, Mail: pagedMail{desk, webui.Placed}, Acts: actsOf(pools[storage.RoleAuth]), Reads: reads, Decisions: decisionDB,
		Project:      Project{Name: o.ProjectName, Dir: o.ProjectDir, BaseCommit: o.ProjectBaseCommit, Volume: o.ProjectVolume, Ref: o.ProjectRef},
		AllowedHosts: []string{addr}, AllowedOrigins: []string{"http://" + addr}, Log: log, RunContext: runs, Wake: seq.Wake,
		Keys: ps.AssignmentKeys(), Runtimes: o.RuntimeNames(), SignedIn: o.SignedIn, Model: o.Model,
		Facts: ConsoleFacts{Products: ps, SandboxImage: o.SandboxImage, Slots: o.Slots, Dynamic: dynamic, Scratch: scratch, OpenProjects: projects, Machines: consoleMachines(o, log), LookedAt: companion.lookedAt, ListensTo: storage.NewAuthStore(pools[storage.RoleAuth]).FirstAccountName, Bosun: companion,
			Models: api.ModelPorts{Prover: proofsOf(o.SandboxImage, prover), Unit: o.Model, Steps: eng.StepKeys}},
	}, vessel, contacts, srcCheck)
	if err != nil {
		return err
	}
	// After the engine's start and recovery. It ends with the runs and is waited for before the pools close.
	looking, stopLooking := bosunContext(ctx, runs)
	wait, err := companion.start(looking)
	if err != nil {
		return err
	}
	waitBosun = wait
	waitVessel, err := startVessel(ctx, o, pools[storage.RoleEngine], pools[storage.RoleAuth], contacts, log)
	if err != nil {
		return err
	}
	stopMail := runMail(ctx, desk)
	return serveThen(func() error {
		err := serve(ctx, ln, h, log)
		stopMail() // the pools are open still: every mail that waits is written
		return err
	}, stopLooking, waitVessel)
}

// bosunContext is the context in which Bosun starts work: it ends with the runs, and also as soon as the server is
// told to stop.
func bosunContext(server, runs context.Context) (context.Context, context.CancelFunc) {
	looking, stop := context.WithCancel(runs)
	after := context.AfterFunc(server, stop)
	return looking, func() { after(); stop() }
}

// serveThen serves and, when the HTTP part has ended, first stops Bosun from starting work and then waits for the
// Vessel.
func serveThen(serve func() error, stopBosun, waitVessel func()) error {
	err := serve()
	stopBosun()
	waitVessel()
	return err
}

// engineConfig is c with the options' part of the engine's composition. A process with
// --project-volume serves an S2 project: its engine is the S2 composition, with the four landing
// ports, from its sandbox image named by digest.
func engineConfig(o Options, c engine.ComposeConfig) engine.ComposeConfig {
	c.SandboxImage, c.IdentityImage, c.ProxyImage = o.SandboxImage, o.IdentityImage, o.ProxyImage
	c.Model, c.MaxTurns, c.Instance, c.Runtime = o.Model, o.MaxTurns, o.Instance, o.Runtime
	c.Slots = o.Slots // 1 unless --slots says 2 (lanes B)
	c.Extra = o.Extras()
	c.S2 = o.ProjectVolume != ""
	c.LandingBackupDir = o.LandingBackupDir
	c.RunTimeout, c.VerifyTimeout = o.RunTimeout, o.VerifyTimeout // zero keeps the engine's
	return c
}
