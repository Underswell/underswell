package prep

import (
	"errors"
	"path"
	"regexp"
	"strings"
	"time"

	"underswell/internal/sandbox"
)

// PrepUser is the user of a preparation's containers: its own UID and group, shared with no other container (design
// dyn-sandbox 4.1).
const PrepUser = "10006:10006"

// LabelPrep carries a preparation run's id on every object the run creates but its cache volume, so that its cleanup
// and the start-up recovery find them; LabelDeps and LabelProject carry a cache volume's whole key and its project.
const (
	LabelPrep    = "uw.prep"
	LabelDeps    = "uw.deps"
	LabelProject = "uw.project"
)

var runID = regexp.MustCompile("^[a-z0-9][a-z0-9-]{2,38}[a-z0-9]$")

// Run is one preparation run: its id, the project, the key's inputs (In.ComposedID is the image the recipe runs in)
// with each input file's content by path, the recipe, the deps proxy's image, what the entry records besides, the
// installation's limits and the run's bound (the owner setting, 15 minutes by default).
type Run struct {
	ID, Project, ProxyImage string
	Image                   string // the image the recipe runs in; "" is In.ComposedID
	In                      KeyInput
	Data                    map[string][]byte
	ToolSHA256              string
	Recipe                  Recipe
	Excluded, Notices       []string
	Secrets                 []string    // the values of the credentials the recipe renders, to redact
	Pairs                   [][2]string // the user and password pairs of the same
	Instance                string      // the installation (its --instance): labels the cache volume and is required to reuse it
	Limits                  sandbox.Limits
	Timeout                 time.Duration
	DenyAddrs               []string // the installation host's addresses, given to the deps proxy at start
	LeftOut                 []string // the data files of the tree a Gradle preparation did not take, each with why
}

func (r Run) net() string    { return "uw-prep-" + r.ID + "-net" }
func (r Run) proxy() string  { return "uw-prep-" + r.ID + "-proxy" }
func (r Run) box() string    { return "uw-prep-" + r.ID }
func (r Run) allow() string  { return "uw-prep-" + r.ID + "-allow" }
func (r Run) inputs() string { return "uw-prep-" + r.ID + "-in" }
func (r Run) label() string  { return "--label=" + LabelPrep + "=" + r.ID }

// inputPath is a clean relative path inside the inputs.
func inputPath(p string) bool {
	return p != "" && p != "." && path.Clean(p) == p && !path.IsAbs(p) && p != ".." && !strings.HasPrefix(p, "../")
}

// check refuses a run that is not a plain id with an image, a proxy image, a bound and the key's recipe, or whose
// inputs and contents differ; it gives the key and a new generation of the cache volume.
func (r Run) check() (string, string, error) {
	if !runID.MatchString(r.ID) || r.ProxyImage == "" || r.In.ComposedID == "" || r.Timeout <= 0 ||
		r.In.Recipe != r.Recipe.Version || len(r.Data) != len(r.In.Files) {
		return "", "", errors.New("prep: the run " + r.ID + " lacks a plain id, an image, a proxy image, a bound or the key's recipe")
	}
	if err := r.checkDeny(); err != nil {
		return "", "", err
	}
	for _, f := range r.In.Files {
		if _, ok := r.Data[f.Path]; !ok || !inputPath(f.Path) {
			return "", "", errors.New("prep: the input " + f.Path + " has no content or is not a clean relative path")
		}
	}
	key, err := Key(r.In)
	if err != nil {
		return "", "", err
	}
	vol, err := newGeneration(r.Project, key)
	return key, vol, err
}

// image is the image the run's containers use: its own, or the key's composed image.
func (r Run) image() string {
	if r.Image != "" {
		return r.Image
	}
	return r.In.ComposedID
}

// cacheLabelArgs are the labels of a cache volume as the arguments of volume create, in a fixed order: its whole key, its
// project and, when the installation has a name, the installation.
func (r Run) cacheLabelArgs(key string) []string {
	a := []string{"--label=" + LabelDeps + "=" + key, "--label=" + LabelProject + "=" + r.Project}
	if r.Instance != "" {
		a = append(a, "--label="+sandbox.LabelInstance+"="+r.Instance)
	}
	return a
}
