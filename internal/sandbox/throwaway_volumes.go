package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// As the recorded rule of 2026-11-151 decides it: the end-to-end suite's project volumes have their own
// name prefix and a uw.project value only that suite uses, uw-project-uwtest<hex>-repository labelled
// uw.project=uwtest<hex>. The one cleanup tool removes a volume of the project-volume shape only when
// this Engine's create is proven: the create adds a nonce label, 128 bits from crypto/rand held only in
// this Engine's memory, and the volume is recorded only when its labels read back exactly the id and
// that nonce; before the removal they are read again. Every inspect error fails closed, and no error is
// read as "absent". Any other volume, a real project or another run's, is refused before Docker removes
// anything. The set is held in memory only: after a restart nothing is removable, and an existing volume
// is never adopted.
//
// Residual risk: between the last inspect and the removal, a foreign actor would have to remove the
// volume and create another under the same 128-bit random name.

// ThrowawayProjectPrefix starts the project id of every throwaway project volume. The production server refuses it
// as a configured project volume; the e2e build accepts only it.
const ThrowawayProjectPrefix = "uwtest"

// ThrowawayNonceLabel carries the nonce that proves this Engine created a throwaway project volume.
const ThrowawayNonceLabel = "uw.creation-nonce"

// labelProject names the project a project volume belongs to.
const labelProject = "uw.project"

// ErrProjectVolumeRemoval is the cleanup tool's refusal to remove a project volume.
var ErrProjectVolumeRemoval = errors.New("the cleanup tool removes no project volume this run did not create")

var (
	throwawayIDPattern = regexp.MustCompile(`^` + ThrowawayProjectPrefix + `[0-9a-f]{1,34}$`)
	tokenPattern       = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// IsThrowawayProjectVolume says whether name is a project volume of the throwaway prefix.
func IsThrowawayProjectVolume(name string) bool {
	id, ok := strings.CutPrefix(name, "uw-project-")
	if !ok {
		return false
	}
	id, ok = strings.CutSuffix(id, "-repository")
	return ok && throwawayIDPattern.MatchString(id) && IsProjectVolume(name)
}

// ThrowawayProjectID is the project id in a throwaway project volume's name, for the e2e suite that
// runs the owner's recipe on that volume (block 0 derives the volume from the id). Any other name
// has none.
func ThrowawayProjectID(name string) (string, bool) {
	if !IsThrowawayProjectVolume(name) {
		return "", false
	}
	return strings.TrimSuffix(strings.TrimPrefix(name, "uw-project-"), "-repository"), true
}

// randomToken is 128 bits from crypto/rand, in lowercase hex.
func randomToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// throwawayProof is what a recorded volume's labels must read: its project id and this Engine's nonce.
type throwawayProof struct{ id, nonce string }

// throwawayVolumes is the set of throwaway project volumes this Engine created and has not removed.
// Its mutex guards the map only: no Docker call, file or database operation is made while it is
// held.
type throwawayVolumes struct {
	mu    sync.Mutex
	names map[string]throwawayProof
}

func (s *throwawayVolumes) add(name string, p throwawayProof) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.names == nil {
		s.names = map[string]throwawayProof{}
	}
	s.names[name] = p
}

func (s *throwawayVolumes) get(name string) (throwawayProof, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.names[name]
	return p, ok
}

func (s *throwawayVolumes) drop(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.names, name)
}

// CreateThrowawayProjectVolume creates an empty throwaway project volume under a fresh random id,
// labelled uw.project=<id> and with this Engine's fresh nonce, and records it as removable only when
// its labels read back exactly both. Anything else, an inspect error included, records nothing,
// removes nothing and fails naming the volume.
func (e *Engine) CreateThrowawayProjectVolume(ctx context.Context) (string, error) {
	newToken := e.newToken
	if newToken == nil {
		newToken = randomToken
	}
	token, err := newToken()
	if err != nil {
		return "", fmt.Errorf("throwaway project id: %w", err)
	}
	nonce, err := newToken()
	if err != nil {
		return "", fmt.Errorf("throwaway nonce: %w", err)
	}
	if !tokenPattern.MatchString(token) || !tokenPattern.MatchString(nonce) || token == nonce {
		return "", errors.New("the throwaway id and nonce must be two different 128-bit hex tokens")
	}
	p := throwawayProof{id: ThrowawayProjectPrefix + token, nonce: nonce}
	name := "uw-project-" + p.id + "-repository"
	if res, err := e.Docker.Run(ctx, nil, "volume", "create", "--label="+labelProject+"="+p.id,
		"--label="+ThrowawayNonceLabel+"="+p.nonce, name); err != nil {
		return "", fmt.Errorf("create %s: %w %s", name, err, res.Stderr)
	}
	if err := e.proveThrowaway(ctx, name, p); err != nil {
		return "", fmt.Errorf("volume %s is not recorded as created by this run, and nothing was removed: %w", name, err)
	}
	e.throwaways.add(name, p)
	return name, nil
}

// ProveThrowaway proves that this Engine created the throwaway project volume name and that its
// labels still read its id and nonce: the proof a removal needs, for a container of the end-to-end
// suite that acts on the volume. Any other volume fails.
func (e *Engine) ProveThrowaway(ctx context.Context, name string) error {
	p, ok := e.throwaways.get(name)
	if !ok {
		return fmt.Errorf("volume %s is not a throwaway project volume this run created", name)
	}
	if err := e.proveThrowaway(ctx, name, p); err != nil {
		return fmt.Errorf("volume %s: %w", name, err)
	}
	return nil
}

// proveThrowaway reads name's labels and requires exactly p's project id and nonce.
func (e *Engine) proveThrowaway(ctx context.Context, name string, p throwawayProof) error {
	res, err := e.Docker.Run(ctx, nil, "volume", "inspect", "--format={{json .Labels}}", name)
	if err != nil {
		return fmt.Errorf("inspect: %w", err)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(res.Stdout), &got); err != nil {
		return fmt.Errorf("its labels are unreadable: %w", err)
	}
	if got[labelProject] != p.id || got[ThrowawayNonceLabel] != p.nonce {
		return fmt.Errorf("its labels are not this run's %s and nonce", labelProject)
	}
	return nil
}

// projectVolumeRemovals returns the project volumes a volume removal names that this Engine cannot
// prove it created: not recorded, or whose labels no longer read its id and nonce. Any other command
// names none.
func (e *Engine) projectVolumeRemovals(ctx context.Context, args []string) []string {
	if len(args) < 2 || args[0] != "volume" || (args[1] != "rm" && args[1] != "remove") {
		return nil
	}
	var refused []string
	for _, a := range args[2:] {
		if !IsProjectVolume(a) {
			continue
		}
		if p, ok := e.throwaways.get(a); !ok || e.proveThrowaway(ctx, a, p) != nil {
			refused = append(refused, a)
		}
	}
	return refused
}

// forgetRemoved drops the throwaway volumes a successful removal named.
func (e *Engine) forgetRemoved(args []string) {
	if len(args) >= 2 && args[0] == "volume" {
		for _, a := range args[2:] {
			e.throwaways.drop(a)
		}
	}
}
