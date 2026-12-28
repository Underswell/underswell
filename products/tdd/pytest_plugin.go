package tdd

import (
	"os"
	"path"
	"slices"
	"strings"
)

// The observer's pytest plugin: written to a new folder of its own outside the run folder right before the test step,
// loaded by -p on that step's own pytest call (a project's own nested pytest gets no -p) and removed after it. The
// approved command does not change. A step that is not "/usr/bin/env ... PYTHONPATH=... -m pytest ..." runs as it is,
// without the plugin. PYTEST_DONT_REWRITE keeps pytest from warning about a module already imported.

const (
	pytestPluginName = "uw_pytest_collected"
	pytestPluginFile = pytestPluginName + ".py"
)

var pytestPluginSource = strings.Join([]string{
	"'''PYTEST_DONT_REWRITE: the file that collected each test, for uw-test-observer.'''",
	"import json",
	"",
	"import pytest",
	"",
	"",
	"def pytest_itemcollected(item):",
	"    chain = item.listchain()",
	"    at = max((i for i, node in enumerate(chain) if isinstance(node, pytest.File)), default=None)",
	"    if at is None or not hasattr(chain[at], 'path'):",
	"        return",
	"    value = [str(chain[at].path)] + [node.name for node in chain[at + 1 :]]",
	"    item.user_properties.append(('" + pytestCollectedProperty + "', json.dumps(value)))",
}, profileNL) + profileNL

// pytestSystem is a host that can make the plugin's new folder, as ObserverHost does; on one that cannot, the step runs
// without the plugin.
type pytestSystem interface {
	MkdirTemp(dir, pattern string) (string, error)
}

var _ pytestSystem = ObserverHost{}

func (ObserverHost) MkdirTemp(dir, pattern string) (string, error) { return os.MkdirTemp(dir, pattern) }

// pytestPlugin writes the plugin and gives the test step's words with it loaded, and the folder it made for it, "" when
// it made none.
func pytestPlugin(sys ObserverSystem, argv []string) (words []string, dir string, err error) {
	at := slices.IndexFunc(argv, func(w string) bool { return strings.HasPrefix(w, "PYTHONPATH=") })
	call := slices.Index(argv, "pytest")
	host, can := sys.(pytestSystem)
	if !can || at < 1 || argv[0] != "/usr/bin/env" || call <= at+1 || argv[call-1] != "-m" {
		return argv, "", nil
	}
	if dir, err = host.MkdirTemp("/tmp", "uw-pytest-plugin-"); err != nil {
		return nil, "", err
	}
	if err := sys.WriteFile(path.Join(dir, pytestPluginFile), []byte(pytestPluginSource)); err != nil {
		return nil, dir, err
	}
	words = slices.Clone(argv)
	words[at] = "PYTHONPATH=" + dir + ":" + strings.TrimPrefix(words[at], "PYTHONPATH=")
	return slices.Insert(words, call+1, "-p", pytestPluginName), dir, nil
}

// pytestPluginRemove removes the plugin and the folder made for it. The container is thrown away with the run, so what
// cannot be removed only stays there.
func pytestPluginRemove(sys ObserverSystem, dir string) {
	for _, p := range []string{path.Join(dir, pytestPluginFile), dir} {
		_ = sys.Remove(p)
	}
}
