package prep

import "underswell/internal/proxy"

// netArgs create the run's internal network, start the deps proxy on it under the alias proxy with the generated
// allowlist read-only, and give the proxy its second leg on the default bridge (engine/args.go's topology).
func (r Run) netArgs() [][]string {
	n := [][]string{{"network", "create", "--internal", r.label(), "--label=uw.role=prep-network", r.net()},
		{"run", "--detach", "--name=" + r.proxy(), "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=64",
			"--memory=128m", "--memory-swap=128m", "--cpus=0.5", "--init", r.label(), "--label=uw.role=prep-proxy",
			"--tmpfs=/tmp:rw,nosuid,nodev,size=16m,uid=10003,mode=0700", "--user=10003:10003", "--network=" + r.net(),
			"--network-alias=proxy", mount(r.allow(), "/uw-allow", "", false), r.ProxyImage, "--allowlist", proxy.DepsAllowlistFile, "--listen", ":3128"},
		{"network", "connect", "bridge", r.proxy()}}
	n[1] = append(n[1], r.exceptionArgs()...)
	return n
}
