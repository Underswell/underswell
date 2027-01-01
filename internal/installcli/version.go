package installcli

import (
	"fmt"
	"io"
)

// version is the release's name. A release build sets it at link time
// (scripts/release-install.sh), with the table of images.
var version = "unreleased"

// schema is the database version this release runs on: the last migration it embeds. It is pinned
// to storage.EmbeddedVersion, so a release with a new migration cannot keep the old number; up
// refuses a database at another version.
const schema = 39

// addedRows: by migration number, the tables that were there before it and to which it adds rows of ours. Each such
// row carries the number in added_schema. It is pinned to the migrations' "-- uw:adds-rows <table>" lines.
var addedRows = map[int][]string{39: {"model_rows"}}

// releaseFacts are release.txt's facts (scripts/release-install.sh), said for a hand install's bootstrap.
var releaseFacts = []string{"OPEN", "OPEN_TASKS", "OPEN_NAMES", "SHALLOW"}

// printVersion prints the release and the images this build installs, each by digest: what the acceptance run records
// (brainstorm/MVP_INSTALLATION.md, step 4). A release lists no language profile image: the toolchains come on use; an
// older release's version output still has such lines.
func printVersion(w io.Writer, m Images) {
	fmt.Fprintln(w, "underswell", version)
	fmt.Fprintln(w, "schema", schema)
	for _, key := range releaseFacts {
		fmt.Fprintln(w, "release "+key+"=yes")
	}
	for _, e := range m.entries() {
		fmt.Fprintln(w, "image "+e[0]+":", e[1])
	}
}
