package installcli

import (
	"encoding/json"
	"strings"
)

// drainCheck is D2: uw-drain-check, unchanged, in a one-shot container of app with the secrets
// volume read-only and the daemon's socket, its manifest on stdin. Items 1 to 3 must pass (V8's
// model assignment check is in item 1); 4 to 6 are printed. When both releases have the same server
// binary the check cannot run (its manifest needs two): D1 stands.
func (u *upgradeRun) drainCheck(app, oldApp, workflow string) error {
	sums, err := imageSums(u, app, serverPath, checkPath)
	if err != nil {
		return err
	}
	old, err := imageSums(u, oldApp, serverPath)
	if err != nil {
		return err
	}
	if old[0] == sums[0] {
		u.say("drain: the server is the same binary in both releases; the drain check needs two, D1's checks stand")
		return nil
	}
	label := `{{index .Config.Labels "com.docker.compose.config-hash"}}`
	res, err := must(u.ctx, u.env.Runner, "read the application's unit", docker("inspect", "--format", label, appContainer))
	if err != nil {
		return err
	}
	m := drainManifest{Schema: "uw-drain-check/1", Scope: "all-tasks", CheckDigest: sums[1], OldDigest: old[0], NewDigest: sums[0],
		OldUnit: strings.TrimSpace(res.Stdout), Daemon: "unix:///run/docker.sock", Workflow: workflow, Q4: "A",
		ExecutionUIDs: []int{0}, ReaderPasswordFile: secretsDir + "/pg_reader_password"}
	m.Cluster.Host, m.Cluster.Port, m.Cluster.Database = "127.0.0.1", 5434, "underswell"
	raw, _ := json.Marshal(m)
	c := docker("run", "--rm", "-i", "--network=container:"+netContainer, "--volume=uw-secrets:"+secretsDir+":ro",
		"--volume="+u.env.Socket+":/run/docker.sock", "--entrypoint=uw-drain-check", app, "--manifest", "/dev/stdin")
	c.Stdin = string(raw)
	if res, err = u.env.Runner.Run(u.ctx, c); err != nil {
		return err
	}
	return u.gate(m, res)
}
