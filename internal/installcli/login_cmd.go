package installcli

// The network and the proxy of a login, by fixed names: the identity container reaches the
// vendor only through the proxy, whose image carries the provider's allowlist.
const (
	loginNet   = "uwinstall-login-net"
	loginProxy = "uwinstall-login-proxy"
)

// proxyEnv names, with the value each gets, every proxy variable the docker client adds to a container from the proxies of
// its own configuration when the command line does not name it: a login container of a provider that lists it gets all of
// them from this command, so no address or password of the account's configuration reaches the identity.
var proxyEnv = []string{"http_proxy=http://proxy:3128", "https_proxy=http://proxy:3128", "ALL_PROXY=http://proxy:3128",
	"all_proxy=http://proxy:3128", "FTP_PROXY=http://proxy:3128", "ftp_proxy=http://proxy:3128", "NO_PROXY=", "no_proxy="}

// loginHarden is the hardening of the reviewed login scripts.
var loginHarden = []string{"--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=256",
	"--memory=1g", "--memory-swap=1g", "--cpus=1", "--init"}

// proxyCmd starts the proxy on the internal network, with the engine's arguments.
func proxyCmd(image string) Cmd {
	args := append([]string{"run", "--detach", "--name=" + loginProxy}, loginHarden...)
	return docker(append(args, "--network="+loginNet, "--network-alias=proxy", "--user=10003:10003", image,
		"--allowlist", "/allowlist", "--listen", ":3128")...)
}

// run is the vendor command line in p's identity image: only the internal network, the
// session volume as its only mount, no file of the host. With terminal it takes the person's.
func (p provider) run(image string, terminal bool, command []string) Cmd {
	args := []string{"run", "--rm"}
	if terminal {
		args = append(args, "-it")
	}
	args = append(args, loginHarden...)
	owner := ",uid=10001,gid=10100,mode=0700"
	args = append(args, "--network="+loginNet, "--user=10001:10100", "--volume="+p.Volume+":/session",
		"--tmpfs=/tmp:rw,size="+p.Tmp+owner, "--tmpfs=/home/agent:rw,size=64m"+owner,
		"--env=HOME=/home/agent", "--env="+p.Home+"=/session",
		"--env=HTTPS_PROXY=http://proxy:3128", "--env=HTTP_PROXY=http://proxy:3128")
	for _, e := range p.Env {
		args = append(args, "--env="+e)
	}
	return docker(append(append(args, image), command...)...)
}
