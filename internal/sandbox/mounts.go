package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SessionVolume is the CLI session of the identity container. No other container may mount it ("How
// the identity container receives its session").
const SessionVolume = "uw-claude-session"

// CodexSessionVolume is the product Codex CLI's session, signed in only by the owner with
// scripts/codex-login.sh. The same rule holds for it: only an identity container mounts it, and
// nothing removes it.
const CodexSessionVolume = "uw-codex-session"

// OpenCodeSessionVolume is the OpenCode CLI's session (route R-D): the owner's key, placed only by
// the owner with scripts/opencode-login.sh. The same rule holds for it: only an identity container
// mounts it (read-only), and nothing removes it.
const OpenCodeSessionVolume = "uw-opencode-session"

// CopilotSessionVolume is the Copilot CLI's session: the person's token, written only by the sign-in.
// The same rule holds for it: only an identity container mounts it (read-only).
const CopilotSessionVolume = "uw-copilot-session"

// IsSessionVolume says whether name is one of the CLI session volumes: a vendor's volume of any
// execution slot (SessionVolumeFor).
func IsSessionVolume(name string) bool {
	for slot := 1; slot <= MaxSessionSlots; slot++ {
		if name == SessionVolumeFor(SessionVolume, slot) || name == SessionVolumeFor(CodexSessionVolume, slot) ||
			name == SessionVolumeFor(OpenCodeSessionVolume, slot) || name == SessionVolumeFor(CopilotSessionVolume, slot) {
			return true
		}
	}
	return false
}

// MaxSessionSlots is the number of execution slots that may have their own CLI sessions: storage.MaxSlots,
// the ceiling of migration 017 (lanes delivery B; the engine pins the two equal).
const MaxSessionSlots = 2

// SessionVolumeFor is the session volume of a vendor's CLI (SessionVolume, CodexSessionVolume, OpenCodeSessionVolume or
// CopilotSessionVolume) for execution slot slot (lanes B: the same account signed in a second time, into its own
// volume): slot 0 or 1 is the vendor's volume as it is today, slot k is "<volume>-<k>". Each is signed in only by the
// owner and mounted only by an identity container.
func SessionVolumeFor(volume string, slot int) string {
	if slot <= 1 {
		return volume
	}
	return fmt.Sprintf("%s-%d", volume, slot)
}

// Mount is one mount of a container: a named volume or a host path.
type Mount struct {
	Source   string
	Target   string
	Volume   bool // Source is a named volume, not a path
	ReadOnly bool
	Subpath  string // of a volume: a clean relative path inside it (volume-subpath), "" for the whole volume
}

// MountChecker is the mount validator, "Docker socket": it refuses any source that is a socket, "/",
// "/proc", "/run", "/etc" or the owner's home (and anything below them), the session volume, and any
// target that is a Docker socket path. The design cites the previous build's checkMount as the idea;
// nothing is copied, this is written for this repository with its own tests.
type MountChecker struct {
	Home string // the owner's home directory
}

// NewMountChecker returns a checker for the user running the engine.
func NewMountChecker() (MountChecker, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return MountChecker{}, fmt.Errorf("mount validator: the owner's home: %w", err)
	}
	return MountChecker{Home: home}, nil
}

// refusedTrees are refused with everything below them; "/" itself is refused alone
// (everything is below it).
var refusedTrees = []string{"/proc", "/run", "/etc"}

// Check returns nil when the mount is acceptable and an error saying why not otherwise.
func (c MountChecker) Check(m Mount) error {
	if !filepath.IsAbs(m.Target) {
		return fmt.Errorf("mount target %q is not an absolute path", m.Target)
	}
	if isDockerSocketPath(m.Target) {
		return fmt.Errorf("mount target %q is a Docker socket path", m.Target)
	}
	if m.Source == "" {
		return errors.New("mount source is empty")
	}
	if m.Subpath != "" && (!m.Volume || !m.ReadOnly || !subpathForm.MatchString(m.Subpath)) {
		return fmt.Errorf("mount subpath %q is not a clean relative path of a read-only volume", m.Subpath)
	}
	if m.Volume {
		return checkVolume(m.Source)
	}
	return c.checkPath(m.Source)
}

var subpathForm = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_.-]*(/[A-Za-z0-9_][A-Za-z0-9_.-]*)*$")

func checkVolume(name string) error {
	if IsSessionVolume(name) {
		return fmt.Errorf("volume %q is a CLI session: it is mounted only in the identity container", name)
	}
	if strings.ContainsAny(name, "/:,") {
		return fmt.Errorf("volume name %q is not a plain name", name)
	}
	return nil
}

func (c MountChecker) checkPath(source string) error {
	if !filepath.IsAbs(source) {
		return fmt.Errorf("mount source %q is not an absolute path", source)
	}
	for _, p := range candidates(source) {
		if isDockerSocketPath(p) {
			return fmt.Errorf("mount source %q is a Docker socket path", source)
		}
		if st, err := os.Stat(p); err == nil && st.Mode()&os.ModeSocket != 0 {
			return fmt.Errorf("mount source %q is a socket", source)
		}
		if p == "/" {
			return fmt.Errorf("mount source %q is the root directory", source)
		}
		for _, tree := range refusedTrees {
			if within(p, tree) {
				return fmt.Errorf("mount source %q is %s or below it", source, tree)
			}
		}
		if c.Home != "" && within(p, filepath.Clean(c.Home)) {
			return fmt.Errorf("mount source %q is the owner's home or below it", source)
		}
	}
	return nil
}

// candidates returns the cleaned path and, when it exists, the path with every symlink
// resolved, so a link into a refused tree is refused too.
func candidates(source string) []string {
	cleaned := filepath.Clean(source)
	out := []string{cleaned}
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil && resolved != cleaned {
		out = append(out, resolved)
	}
	return out
}

func within(path, tree string) bool {
	return path == tree || strings.HasPrefix(path, tree+"/")
}

func isDockerSocketPath(p string) bool {
	return strings.HasSuffix(filepath.Clean(p), "docker.sock")
}
