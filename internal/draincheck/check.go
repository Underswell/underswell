package draincheck

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"underswell/internal/models"
	"underswell/internal/position"
	"underswell/internal/product"
	"underswell/internal/sandbox"
)

// Store is what the check reads of the database, as uw_reader: every task ID, whether a task has an
// open attempt (the progress indicator, the one live read), a task's settled phases and the settled
// attempts awaiting a verdict.
type Store interface {
	TaskIDs(ctx context.Context) ([]string, error)
	TaskOpen(ctx context.Context, taskID string) (bool, error)
	Phases(ctx context.Context, taskID string) ([]position.Phase, error)
	Unverified(ctx context.Context) ([]string, error)
	// CurrentAssignment is the current model assignment's entries, and whether a revision is stored.
	CurrentAssignment(ctx context.Context) (entries []models.Entry, stored bool, err error)
	// TaskSteps is the number of steps of the workflow of the task's own product (the product its stored input selects). A task
	// no known product takes, or whose product has no step, is ErrTaskWorkflowUnknown; any other error is a failed read.
	TaskSteps(ctx context.Context, taskID string) (int, error)
}

// ErrReaderRole is a database login that is not uw_reader.
var ErrReaderRole = errors.New("the database login is not uw_reader")

// ErrTaskWorkflowUnknown is a task whose own workflow no product this binary knows has: its history cannot be judged.
var ErrTaskWorkflowUnknown = errors.New("no known workflow is the task's own")

// Facts are what the command measured of itself before the check: its own executable's digest,
// its user ID and the Docker endpoint it would use.
type Facts struct {
	SelfDigest string
	UID        int
	DockerHost string
}

// Check is one run of the drain check. Workflows maps each workflow definition this binary knows
// (its digest) to its number of steps; the manifest's workflow is item 1's identity only, and the
// steps of each task come from the Store (TaskSteps), never from the manifest.
type Check struct {
	Manifest    Manifest
	ManifestErr error
	Facts       Facts
	Store       Store
	StoreErr    error
	Inventory   Inventory
	Workflows   map[string]int
	Keys        []models.Key // the model assignment keys of the products this binary knows
}

// refusal is one named refusal of an item: its fixed reason and what it names.
type refusal struct{ reason, subject string }

// item is one numbered report item: its PASS text, or its refusals.
type item struct {
	pass     string
	refusals []refusal
	notRun   bool
}

func (it *item) refuse(reason, subject string) {
	it.refusals = append(it.refusals, refusal{reason, subject})
}

// Run makes the check and writes its report to out. It returns true only when every item passed. It
// changes nothing: it reads the Store and the Inventory, sequentially, twice.
func (c *Check) Run(ctx context.Context, out io.Writer) bool {
	var items [6]item
	c.identity(&items[0])
	if len(items[0].refusals) > 0 {
		for i := 1; i < len(items); i++ {
			items[i].notRun = true
		}
		return write(out, items)
	}
	first := observe(ctx, c.Store, c.Inventory)
	second := observe(ctx, c.Store, c.Inventory)
	c.scope(&items[0], first)
	c.assignment(ctx, &items[0])
	openWork(&items[1], first)
	judgments(&items[2], first)
	workflows(&items[3], first)
	cleanup(&items[4], first)
	stable(&items[5], first, second)
	return write(out, items)
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// identity is item 1's checks that need no read: the manifest, the binaries, the execution
// identity, the access bindings, the workflow and the database login.
func (c *Check) identity(it *item) {
	m, f := c.Manifest, c.Facts
	if c.ManifestErr != nil {
		if errors.Is(c.ManifestErr, ErrInterfaceUnapproved) {
			it.refuse("INTERFACE_UNAPPROVED", "manifest")
		} else {
			it.refuse("IDENTITY_MISMATCH", "manifest")
		}
		return
	}
	if m.Schema != ManifestSchema {
		it.refuse("IDENTITY_MISMATCH", "schema")
	}
	for _, d := range []struct{ name, value string }{{"check-digest", m.CheckDigest}, {"old-digest", m.OldDigest}, {"new-digest", m.NewDigest}} {
		if !sha256Hex.MatchString(d.value) {
			it.refuse("IDENTITY_MISMATCH", d.name)
		}
	}
	if sha256Hex.MatchString(m.CheckDigest) && f.SelfDigest != m.CheckDigest {
		it.refuse("IDENTITY_MISMATCH", "check-digest")
	}
	if m.OldDigest == m.NewDigest {
		it.refuse("IDENTITY_MISMATCH", "old-equals-new")
	}
	if m.OldUnit == "" || m.Cluster.Host == "" || m.Cluster.Port == 0 || m.Cluster.Database == "" {
		it.refuse("IDENTITY_MISMATCH", "old-unit-or-cluster")
	}
	if m.Q4 != "A" {
		it.refuse("EXECUTION_IDENTITY_UNAPPROVED", "q4="+m.Q4)
	}
	if !slices.Contains(m.ExecutionUIDs, f.UID) {
		it.refuse("EXECUTION_IDENTITY_UNAPPROVED", fmt.Sprintf("uid=%d", f.UID))
	}
	if m.Daemon == "" || f.DockerHost != m.Daemon {
		it.refuse("ACCESS_BINDING_MISMATCH", "daemon")
	}
	if !filepath.IsAbs(m.ReaderPasswordFile) {
		it.refuse("ACCESS_BINDING_MISMATCH", "reader-password-file")
	}
	if c.Workflows[m.Workflow] < 1 {
		it.refuse("WORKFLOW_UNKNOWN", m.Workflow)
	}
	if m.Scope != ScopeAllTasks {
		it.refuse("SCOPE_INCOMPLETE", "scope="+m.Scope)
	}
	switch {
	case errors.Is(c.StoreErr, ErrReaderRole):
		it.refuse("READER_ROLE_MISMATCH", "database-login")
	case c.StoreErr != nil || c.Store == nil:
		it.refuse("READ_FAILED", "database")
	}
	if len(it.refusals) == 0 {
		it.pass = fmt.Sprintf("identity scope=%s reader=uw_reader old=%s new=%s cluster=%s daemon=%s old-unit=%s workflow=%s q4=A uid=%d",
			m.Scope, m.OldDigest, m.NewDigest, m.Cluster, m.Daemon, m.OldUnit, m.Workflow, f.UID)
	}
}

// assignment is item 1's model assignment check, one read outside item 6's comparison: keys that
// product.CheckKeys refuses are ASSIGNMENT_KEYS_UNKNOWN, a failed read is READ_FAILED, and a stored
// revision needs an entry for every key, else one ASSIGNMENT_MISSING per key. No stored revision
// passes.
func (c *Check) assignment(ctx context.Context, it *item) {
	if product.CheckKeys(c.Keys) != nil {
		it.refuse("ASSIGNMENT_KEYS_UNKNOWN", "keys")
		return
	}
	entries, stored, err := c.Store.CurrentAssignment(ctx)
	if err != nil {
		it.refuse("READ_FAILED", "assignment")
		return
	}
	if !stored {
		return
	}
	have := map[models.Key]bool{}
	for _, e := range entries {
		have[models.Key{Product: e.Product, Role: e.Role}] = true
	}
	for _, k := range c.Keys {
		if !have[k] {
			it.refuse("ASSIGNMENT_MISSING", k.Product+"/"+k.Role)
		}
	}
}

// observation is one complete, sequential read of the database and the daemon. A read that
// failed is kept as its error, never as an empty answer.
type observation struct {
	tasks      []string
	tasksErr   error
	open       map[string]bool
	openErr    map[string]error
	phases     map[string][]position.Phase
	phasesErr  map[string]error
	steps      map[string]int   // each task's own step count
	stepsErr   map[string]error // a failed read of it
	unknown    map[string]bool  // a task whose own workflow is unknown
	unverified []string
	unvErr     error
	resources  []Resource
	invErr     error
}

func observe(ctx context.Context, s Store, inv Inventory) observation {
	o := observation{open: map[string]bool{}, openErr: map[string]error{}, phases: map[string][]position.Phase{}, phasesErr: map[string]error{},
		steps: map[string]int{}, stepsErr: map[string]error{}, unknown: map[string]bool{}}
	o.tasks, o.tasksErr = s.TaskIDs(ctx)
	if o.tasksErr == nil {
		for _, id := range o.tasks {
			if open, err := s.TaskOpen(ctx, id); err != nil {
				o.openErr[id] = err
			} else {
				o.open[id] = open
			}
			if ph, err := s.Phases(ctx, id); err != nil {
				o.phasesErr[id] = err
			} else {
				o.phases[id] = ph
			}
			switch n, err := s.TaskSteps(ctx, id); {
			case errors.Is(err, ErrTaskWorkflowUnknown), err == nil && n < 1:
				o.unknown[id] = true
			case err != nil:
				o.stepsErr[id] = err
			default:
				o.steps[id] = n
			}
		}
	}
	o.unverified, o.unvErr = s.Unverified(ctx)
	o.resources, o.invErr = inv.Resources(ctx)
	return o
}

// complete reports whether every read of o answered.
func (o observation) complete() bool {
	return o.tasksErr == nil && len(o.openErr) == 0 && len(o.phasesErr) == 0 && len(o.stepsErr) == 0 && o.unvErr == nil && o.invErr == nil
}

// taskSteps is the step count of task id's own workflow. When it has none it refuses the task in it
// and says so: a failed read is READ_FAILED, a workflow no known product has is WORKFLOW_UNKNOWN.
func (o observation) taskSteps(it *item, id string) (int, bool) {
	switch {
	case o.stepsErr[id] != nil:
		it.refuse("READ_FAILED", "task "+id)
	case o.unknown[id]:
		it.refuse("WORKFLOW_UNKNOWN", "task "+id)
	default:
		return o.steps[id], true
	}
	return 0, false
}

// settledAttempts maps every settled attempt of o to its task.
func (o observation) settledAttempts() map[string]string {
	out := map[string]string{}
	for task, phases := range o.phases {
		for _, p := range phases {
			out[p.AttemptID] = task
		}
	}
	return out
}

// scope completes item 1 with the reads: the enumeration, and every unverified attempt belonging
// to an enumerated task.
func (c *Check) scope(it *item, o observation) {
	if o.tasksErr != nil {
		it.refuse("READ_FAILED", "task-ids")
		it.pass = ""
		return
	}
	if o.unvErr == nil && len(o.phasesErr) == 0 {
		known := o.settledAttempts()
		for _, a := range o.unverified {
			if _, ok := known[a]; !ok {
				it.refuse("SCOPE_INCOMPLETE", "attempt "+a)
			}
		}
	}
	if len(it.refusals) > 0 {
		it.pass = ""
		return
	}
	it.pass = strings.Replace(it.pass, " q4=A", fmt.Sprintf(" tasks=%d q4=A", len(o.tasks)), 1)
}

// openWork is item 2: no enumerated task has an open attempt.
func openWork(it *item, o observation) {
	if o.tasksErr != nil {
		it.refuse("READ_FAILED", "task-ids")
		return
	}
	for _, id := range o.tasks {
		switch {
		case o.openErr[id] != nil:
			it.refuse("READ_FAILED", "task "+id)
		case o.open[id]:
			it.refuse("OPEN_ATTEMPT", "task "+id)
		}
	}
	it.pass = "open-attempts=0"
}

// judgments is item 3: every succeeded phase has its verdict. One awaiting the verifier's recovery
// (in Unverified) is pending; one that is not there cannot be classified.
func judgments(it *item, o observation) {
	if o.tasksErr != nil {
		it.refuse("READ_FAILED", "task-ids")
	}
	if o.unvErr != nil {
		it.refuse("READ_FAILED", "unverified")
	}
	if len(o.unverified) > 0 && o.unvErr == nil {
		known := o.settledAttempts()
		for _, a := range o.unverified {
			if _, ok := known[a]; !ok {
				it.refuse("PENDING_JUDGMENT", "attempt "+a)
			}
		}
	}
	for _, id := range o.tasks {
		if o.phasesErr[id] != nil {
			it.refuse("READ_FAILED", "task "+id)
			continue
		}
		if steps, ok := o.taskSteps(it, id); ok {
			if _, err := position.Derive(steps, o.phases[id]); err != nil {
				it.refuse("HISTORY_INVALID", "task "+id)
			}
		}
		for _, p := range o.phases[id] {
			if p.Status != "succeeded" || p.Verdict != "" {
				continue
			}
			reason := "JUDGMENT_ELIGIBILITY_UNKNOWN"
			if o.unvErr == nil && slices.Contains(o.unverified, p.AttemptID) {
				reason = "PENDING_JUDGMENT"
			}
			it.refuse(reason, "attempt "+p.AttemptID+" task "+id)
		}
	}
	it.pass = "pending-judgments=0"
}

// workflows is item 4: every task's derived position is complete or failed.
func workflows(it *item, o observation) {
	if o.tasksErr != nil {
		it.refuse("READ_FAILED", "task-ids")
		return
	}
	transfers := map[string]bool{}
	for _, r := range o.resources {
		if r.Kind == "volume" && r.Labels[sandbox.LabelTransfer] != "" {
			transfers[r.Labels[sandbox.LabelTransfer]] = true
		}
	}
	terminal := 0
	for _, id := range o.tasks {
		if o.phasesErr[id] != nil {
			it.refuse("READ_FAILED", "task "+id)
			continue
		}
		steps, ok := o.taskSteps(it, id)
		if !ok {
			continue
		}
		pos, err := position.Derive(steps, o.phases[id])
		if err != nil {
			it.refuse("HISTORY_INVALID", "task "+id)
			continue
		}
		switch pos.State {
		case position.Complete, position.Failed:
			terminal++
		case position.Fresh:
			it.refuse("FRESH_OR_ADMISSION_UNKNOWN", "task "+id)
		case position.Unverified:
			it.refuse("UNVERIFIED_WORKFLOW", "task "+id)
		case position.Interrupted:
			reason, last := "INTERRUPTED_WORKFLOW", o.phases[id][pos.Done-1].AttemptID
			if transfers[last] {
				reason = "SUCCESSOR_NOT_OPENED"
			}
			it.refuse(reason, fmt.Sprintf("task %s passed=%d next=%d", id, pos.Done, pos.Next))
		default:
			it.refuse("HISTORY_INVALID", "task "+id)
		}
	}
	it.pass = fmt.Sprintf("terminal-workflows=%d unfinished=0", terminal)
}

// cleanup is item 5: no object of the daemon carries an Underswell label. Each one that does is
// named: a cleanup still pending when its owner is a settled attempt and its name is the one the
// engine derives, an unknown owner otherwise. Nothing is removed.
func cleanup(it *item, o observation) {
	var inc *IncompleteError
	switch {
	case errors.As(o.invErr, &inc):
		for _, n := range inc.Names {
			it.refuse("RESOURCE_INVENTORY_INCOMPLETE", n)
		}
		return
	case o.invErr != nil:
		it.refuse("READ_FAILED", "inventory")
		return
	}
	known := o.settledAttempts()
	for _, r := range o.resources {
		reason, owner := classify(r, known)
		switch {
		case reason == "":
		case owner == "":
			it.refuse(reason, r.Kind+" "+r.Name)
		case reason == "CHECK_CLEANUP_PENDING":
			it.refuse(reason, r.Kind+" "+r.Name+" check "+owner)
		default:
			it.refuse(reason, r.Kind+" "+r.Name+" attempt "+owner)
		}
	}
	it.pass = "pending-transfers=0 pending-snapshots=0 leftover-containers=0 unresolved=0"
}

// ownerLabels are the labels that name the attempt an object belongs to.
var ownerLabels = []string{sandbox.LabelAttempt, sandbox.LabelSnapshot, sandbox.LabelTransfer, sandbox.LabelCheck}

// classify says why r stops the drain, and its owner attempt: "" when r carries no Underswell
// label (a label key starting "uw.") and is not the check's business.
func classify(r Resource, known map[string]string) (reason, owner string) {
	ours := false
	owners := map[string]string{}
	for k, v := range r.Labels {
		if strings.HasPrefix(k, "uw.") {
			ours = true
		}
		if slices.Contains(ownerLabels, k) {
			owners[k] = v
		}
	}
	if !ours {
		return "", ""
	}
	values := map[string]bool{}
	for _, v := range owners {
		values[v] = true
	}
	if len(values) != 1 {
		return "RESOURCE_OWNER_UNKNOWN", ""
	}
	for _, v := range owners {
		owner = v
	}
	if owners[sandbox.LabelCheck] != "" { // before the settled-attempt lookup: a check id is never in known
		return classifyCheck(r, owner, len(owners))
	}
	if _, ok := known[owner]; !ok || !sandbox.ValidAttemptID(owner) {
		return "RESOURCE_OWNER_UNKNOWN", ""
	}
	switch {
	case r.Kind == "container":
		return "CONTAINER_CLEANUP_PENDING", owner
	case owners[sandbox.LabelTransfer] != "" && len(owners) == 1:
		if r.Kind != "volume" || r.Name != sandbox.TransferVolume(owner) {
			return "RESOURCE_OWNER_UNKNOWN", ""
		}
		return "TRANSFER_CLEANUP_PENDING", owner
	case owners[sandbox.LabelSnapshot] != "" && len(owners) == 1:
		if r.Kind != "volume" || (r.Name != sandbox.SnapshotVolume(owner) && r.Name != sandbox.VerifierScratchVolume(owner)) {
			return "RESOURCE_OWNER_UNKNOWN", ""
		}
		return "SNAPSHOT_CLEANUP_PENDING", owner
	case owners[sandbox.LabelAttempt] != "" && len(owners) == 1:
		return "CONTAINER_CLEANUP_PENDING", owner
	}
	return "RESOURCE_OWNER_UNKNOWN", ""
}

// classifyCheck says why an object of the project check cid stops the drain: the check's own volume, container or guard, by
// name and with no other owner label, is a cleanup still pending (a check never survives a restart); anything else is unknown.
func classifyCheck(r Resource, cid string, labels int) (reason, owner string) {
	names := map[string]string{"volume " + sandbox.CheckScratchVolume(cid): "", "container " + sandbox.CheckContainer(cid): "", "container " + sandbox.CheckGuardContainer(cid): ""}
	if _, ok := names[r.Kind+" "+r.Name]; !ok || labels != 1 || !sandbox.ValidCheckID(cid) {
		return "RESOURCE_OWNER_UNKNOWN", ""
	}
	return "CHECK_CLEANUP_PENDING", cid
}

// stable is item 6: the two complete observations agree.
func stable(it *item, first, second observation) {
	if !first.complete() || !second.complete() {
		it.refuse("INVENTORY_INCOMPLETE", "")
		return
	}
	for _, part := range []struct {
		name string
		a, b any
	}{
		{"tasks", first.tasks, second.tasks},
		{"progress", first.open, second.open},
		{"phases", first.phases, second.phases},
		{"steps", first.steps, second.steps},
		{"unknown-workflows", first.unknown, second.unknown},
		{"unverified", first.unverified, second.unverified},
		{"resources", first.resources, second.resources},
	} {
		if !reflect.DeepEqual(part.a, part.b) {
			it.refuse("STATE_CHANGED", part.name)
		}
	}
	it.pass = "unchanged-observations scope=point-in-time"
}

// write prints the items in order, each refusal on its own line sorted by reason and subject, and
// the result. It returns whether every item passed.
func write(out io.Writer, items [6]item) bool {
	ok := true
	for i, it := range items {
		n := i + 1
		switch {
		case it.notRun:
			ok = false
			fmt.Fprintf(out, "%d NOT-RUN item 1 refused\n", n)
		case len(it.refusals) > 0:
			ok = false
			rs := slices.Clone(it.refusals)
			slices.SortFunc(rs, func(a, b refusal) int {
				return cmp.Or(cmp.Compare(a.reason, b.reason), cmp.Compare(a.subject, b.subject))
			})
			rs = slices.Compact(rs)
			for _, r := range rs {
				fmt.Fprintln(out, strings.TrimSpace(fmt.Sprintf("%d REFUSED %s %s", n, r.reason, r.subject)))
			}
		default:
			fmt.Fprintf(out, "%d PASS %s\n", n, it.pass)
		}
	}
	if ok {
		fmt.Fprintln(out, "RESULT PASS")
	} else {
		fmt.Fprintln(out, "RESULT REFUSED")
	}
	return ok
}
