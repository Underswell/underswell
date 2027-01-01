package installcli

import (
	"context"
	"strings"
)

// ensureImages has the daemon hold every image of the table that a registry serves, in the table's
// order, and looks for the identity images. Those are never pulled: a login builds them on this
// machine. With no provider connected up goes on with a warning, since only an attempt needs one
// (lane A proof, observation O5); the image of a connected provider must be there, or the server
// would not start.
func ensureImages(ctx context.Context, std IO, env Env) error {
	m := env.Images
	for _, image := range m.table() {
		if err := ensureImage(ctx, env, image); err != nil {
			return err
		}
	}
	var found []Finding
	for _, c := range append(append([]Connected{m.Primary}, m.extras()...), Connected{Identity: m.Identity}) {
		if c.Identity == "" {
			continue
		}
		res, err := env.Runner.Run(ctx, docker("image", "inspect", "--format", "{{.Id}}", c.Identity))
		if err != nil {
			return err
		}
		present, err := inspectPresence("image", c.Identity, res)
		if err != nil {
			return err
		}
		if !present && c.Name != "" {
			found = append(found, stop("identity", "the "+c.Name+" identity image "+c.Identity+" is not on this machine any more: the application would not start",
				"underswell login "+c.Name+" builds it again; your sign-in is kept"))
		} else if !present {
			found = append(found, Finding{Check: "identity",
				Detail: "the identity image " + c.Identity + " is not on this machine: no attempt can start",
				Next:   "underswell login claude    # or codex: builds it"})
		}
	}
	if m.Primary.Name == "" && m.Identity == "" {
		found = append(found, Finding{Check: "provider", Detail: "no provider is connected: no attempt can run yet",
			Next: strings.TrimSpace(nextSteps[1])})
	}
	return reportPreflight(std.Stdout, found)
}
