package installcli

import (
	"context"
	"net/http"
	"time"
)

// Env is everything the command takes from the machine; Host is the real one.
type Env struct {
	Runner   Runner // docker and git
	Images   Images // the images of this build, by digest
	StateDir string // the directory of the registration record
	User     string // the account, for the linger check
	Socket   string // the daemon's socket: the docker client's and the one mounted into the application

	OpenPrefix string // of the open mode's images and containers; empty: uw-open-

	DockerHost string // DOCKER_HOST as the account set it; empty when the command chose Socket itself
	Rootless   string // the account's own rootless socket: the remedy for a wrong DOCKER_HOST

	DaemonConfig string // the rootless daemon's daemon.json (images trust lists insecure-transport hosts there); empty: none

	Policy []byte // the release's toolchain policy; the install command hands it over, empty in a build that carries none

	PortFree func(addr string) bool            // can the address be listened on now
	DiskFree func(path string) (uint64, error) // free bytes of the file system holding path
	Sleep    func(d time.Duration)             // the wait between two database probes

	HTTP http.RoundTripper // the requests to the setup wizard; nil: the default

	Resolve func(folder string) (string, error) // the folder with its links resolved; nil: filepath.EvalSymlinks

	Terminal func() bool                                   // is the command's stdin a terminal
	Locale   string                                        // the person's locale, as LC_ALL, LC_MESSAGES or LANG say it
	Line     func(ctx context.Context) string              // one line that the user types; "": the user leaves
	Attach   func(ctx context.Context, c Cmd) (int, error) // run c on the command's own terminal; its exit code

	// The placed releases and the command.
	DataDir string                                 // releases/VERSION/ of install.sh are under it
	Link    string                                 // the command the account runs: a link to the current release's
	Self    string                                 // this command's own file, links resolved
	Exec    func(path string, args []string) error // hand the run to another release's command
	Now     func() time.Time                       // the clock of an upgrade's ID

	unlockWizard func() // lets go of the wizard lock this run holds (Run sets it)
	locked       bool   // the upgrade's lock is this run's already, or its parent rollback's
	upgrading    bool   // up ends an upgrade: the key of the page that exists stays
	placeIn      string // set to read a command installed by hand: bootstrap writes here and leaves the command
}
