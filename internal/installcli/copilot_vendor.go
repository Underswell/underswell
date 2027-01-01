package installcli

import (
	"underswell/internal/sandbox"
)

// copilotVendor is the Copilot session volume of a slot and the hosts its program reaches.
var copilotVendor = provider{Name: "copilot", Volume: sandbox.CopilotSessionVolume,
	Version: copilotPin["VERSION"], Allowlist: copilotAllowlist}

// copilotHeld is what a slot's volume holds, against the slot's record.
type copilotHeld int

const (
	copilotLost  copilotHeld = iota // the volume is gone
	copilotNone                     // no token
	copilotOther                    // a token this installation did not mark: never taken by itself
	copilotOurs
)

// The scripts run as the volume's owner, without network. None of them prints a token, and none
// takes one as an argument.
const (
	copilotDir = "d=/session/copilot; "

	copilotReadScript = copilotDir + `[ -s "$d/token" ] || { echo UW-COPILOT:none; exit 0; }
m=$(head -c 64 "$d/mark" 2>/dev/null)
echo "UW-COPILOT:token $(date -u -r "$d/token" +%F) ${m:--}"`

	// $1 the candidate's mark in the name, $2 the new mark. The token goes first: a cut after
	// it leaves a checked token; a cut after the mark leaves marks that differ.
	copilotCommitScript = copilotDir + `c="$d/token.$1"
umask 077
[ -s "$c" ] || exit 71
mv -f "$c" "$d/token" || exit 70
printf %s "$2" > "$d/mark.$1" && mv -f "$d/mark.$1" "$d/mark" || exit 70
find "$d" -maxdepth 1 \( -name 'token.*' -o -name 'mark.*' \) -mmin +1440 -exec rm -f {} +
exit 0`

	copilotDropScript = copilotDir + `rm -f "$d/token.$1"`
)

// copilotContainer is a container of the release's own image with only the volume, no network.
func copilotContainer(env Env, volume string, readOnly, terminal bool, script string, args ...string) Cmd {
	v := "--volume=" + volume + ":/session"
	if readOnly {
		v += ":ro"
	}
	a := []string{"run", "--rm"}
	if terminal {
		a = append(a, "-it")
	}
	a = append(append(a, loginHarden...), "--network=none", "--user=10001:10100", v, "--entrypoint=sh", env.Images.App, "-c", script, "uw-copilot")
	return docker(append(a, args...)...)
}
