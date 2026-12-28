// Package draincheck is the drain check: one read-only command that reports whether every admitted
// workflow of the old release has ended, judged and been cleaned up, before the owner switches
// binaries. It changes nothing and starts nothing; its report goes to stdout and is never stored.
package draincheck

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"underswell/internal/product"
)

// ManifestSchema is the schema of the reviewed release manifest this check reads.
const ManifestSchema = "uw-drain-check/1"

// ScopeAllTasks is the only scope: every stored task.
const ScopeAllTasks = "all-tasks"

// Manifest is the reviewed release manifest ("One proposed owner command"). It binds the check's
// own executable, the old and the new engine executables, the old unit, the cluster and the daemon,
// the old workflow definition, the Q4 option, the execution UIDs and the reader password file's
// path. It holds no secret.
type Manifest struct {
	Schema             string  `json:"schema"`
	Scope              string  `json:"scope"`
	CheckDigest        string  `json:"check_digest"`
	OldDigest          string  `json:"old_digest"`
	NewDigest          string  `json:"new_digest"`
	OldUnit            string  `json:"old_unit"`
	Cluster            Cluster `json:"cluster"`
	Daemon             string  `json:"daemon"`
	Workflow           string  `json:"workflow"`
	Q4                 string  `json:"q4"`
	ExecutionUIDs      []int   `json:"execution_uids"`
	ReaderPasswordFile string  `json:"reader_password_file"`
}

// Cluster is the database the check reads, as uw_reader.
type Cluster struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
}

func (c Cluster) String() string { return fmt.Sprintf("%s:%d/%s", c.Host, c.Port, c.Database) }

// ErrInterfaceUnapproved is a manifest that asks for something the owner has not approved, such as
// a timeout or an output bound: any field outside the schema.
var ErrInterfaceUnapproved = errors.New("interface unapproved")

// ParseManifest reads one manifest. A field outside the schema is ErrInterfaceUnapproved; the
// error names the field, never a value.
func ParseManifest(r io.Reader) (Manifest, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Manifest{}, fmt.Errorf("read the manifest: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		if field, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return Manifest{}, fmt.Errorf("manifest field %s: %w", field, ErrInterfaceUnapproved)
		}
		return Manifest{}, errors.New("the manifest is not valid JSON of its schema")
	}
	if dec.More() {
		return Manifest{}, errors.New("the manifest holds more than one JSON value")
	}
	return m, nil
}

// WorkflowDigest is the SHA-256 of p's workflow definition: its steps in order, every field. The
// manifest names the old release's workflow by it.
func WorkflowDigest(p product.Product) string {
	data, err := json.Marshal(p.Steps())
	if err != nil {
		panic(fmt.Sprintf("draincheck: a workflow of plain data did not marshal: %v", err))
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// OneStepWorkflow is the digest of the one-step product's workflow. scripts/release-install.sh reads it from this line
// and writes it into the release's release.txt for the upgrade's drain check.
const OneStepWorkflow = "1873c249f36d5de25cf61480e83f1e36bca9d0a85f27c12b97f258d7b6433703"

// KnownWorkflows maps the digest of each product's workflow to its number of steps.
func KnownWorkflows(products ...product.Product) map[string]int {
	out := map[string]int{}
	for _, p := range products {
		out[WorkflowDigest(p)] = len(p.Steps())
	}
	return out
}
