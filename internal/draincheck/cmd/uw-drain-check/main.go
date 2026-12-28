// Command uw-drain-check is the drain check:
//
//	uw-drain-check --manifest <reviewed-release-manifest>
//
// It prints the six numbered, secret-free report items to stdout and exits 0 only when every item
// passes, 1 when the check refuses and 2 when its arguments are wrong. It reads the database as
// uw_reader and lists and inspects the Docker daemon; it changes nothing and starts nothing. The
// owner runs it as the underswell account.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"underswell/internal/draincheck"
	"underswell/internal/models"
	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/selfdigest"
	"underswell/products/planner"
	"underswell/products/sounder"
	"underswell/products/tdd"
)

// knownWorkflows are the workflow definitions this binary can check a release against: the product's
// one-step workflow and its three-step workflow, and since P6 the Planner's one step, as data only (no
// behaviour of the product is called for them). A manifest naming any other is WORKFLOW_UNKNOWN. The
// Sounder's one step joins them.
var knownWorkflows = draincheck.KnownWorkflows(tdd.Product(), tdd.Workflow(), planner.Product(), sounder.Product())

// knownProducts are the products an installation runs, composed as the server composes them (the
// TDD set, the Planner and the Sounder): the set a task's own workflow is selected from by its stored
// input (TaskSteps). This is the one place the check calls a decoder of the products, in the
// composition root, and it reads no other behaviour of them.
var knownProducts = product.Set(append(append(tdd.Products(), planner.Product()), sounder.Product()))

// storedProducts are read and placed and never created here: an open task stays in the database whatever project is
// active.
var storedProducts = product.Set{tdd.OpenWorkflow()}

// knownKeys are the model assignment keys of the same four definitions, as data only: item 1 refuses
// a stored revision without an entry for each.
var knownKeys = product.Set{tdd.Product(), tdd.Workflow(), planner.Product(), sounder.Product()}.AssignmentKeys()

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	env := environment{
		selfDigest: ownDigest,
		uid:        os.Getuid(),
		dockerHost: os.Getenv("DOCKER_HOST"),
		inventory:  draincheck.DockerInventory{Docker: sandbox.CLI{}},
		workflows:  knownWorkflows,
		keys:       knownKeys,
		openStore:  openStore,
	}
	os.Exit(run(ctx, os.Args[1:], env, os.Stdout, os.Stderr))
}

// environment is what run measures and opens; each part can be replaced.
type environment struct {
	selfDigest func() (string, error)
	uid        int
	dockerHost string
	inventory  draincheck.Inventory
	workflows  map[string]int
	keys       []models.Key
	openStore  func(context.Context, draincheck.Manifest) (draincheck.Store, func(), error)
}

// run parses the arguments, reads the manifest, measures the facts, opens the store and makes
// the check. Its messages name no value.
func run(ctx context.Context, args []string, env environment, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("uw-drain-check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("manifest", "", "")
	if err := fs.Parse(args); err != nil || *path == "" || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: uw-drain-check --manifest <reviewed-release-manifest>")
		return 2
	}
	c := &draincheck.Check{Inventory: env.inventory, Workflows: env.workflows, Keys: env.keys}
	c.Manifest, c.ManifestErr = readManifest(*path)
	digest, err := env.selfDigest()
	if err != nil {
		digest = ""
	}
	c.Facts = draincheck.Facts{SelfDigest: digest, UID: env.uid, DockerHost: env.dockerHost}
	if c.ManifestErr == nil {
		store, closeStore, err := env.openStore(ctx, c.Manifest)
		c.Store, c.StoreErr = store, err
		if err == nil {
			defer closeStore()
		}
	} else {
		c.StoreErr = errors.New("no manifest")
	}
	if c.Run(ctx, stdout) {
		return 0
	}
	return 1
}

// ownDigest is the SHA-256 of the running executable in the manifest's check_digest form.
// selfdigest.Read writes it "sha256:<hex>"; the manifest binds the bare hex.
func ownDigest() (string, error) {
	d, err := selfdigest.Read()
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(d, "sha256:"), nil
}

func readManifest(path string) (draincheck.Manifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return draincheck.Manifest{}, errors.New("the manifest cannot be read")
	}
	defer f.Close()
	return draincheck.ParseManifest(f)
}
