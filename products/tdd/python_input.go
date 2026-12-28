package tdd

import (
	"encoding/json"
	"path"
	"strings"
)

// The Python task input (rules 7 and 8): the same task-fixed input as DecodeInput, with the language "python"; every
// named test's package is a pytest test module (test_*.py or *_test.py: the pytest decoder's package is the case's
// file); every test path is such a module or a .py file under a tests directory; rule 7 (e): every implementation entry
// lies inside a package folder at the root or under src/ (wordcount/ or src/wordcount/, not src/ or os.py), whose name
// hides no module of the test run (python_layout.go); and G5's rules with the Python control files: pytest and project
// configuration, requirement and lock files, bytecode, path files, extension modules (a *.so beside a .py is imported
// first) and the interpreter's site hooks.
var pythonControl = []string{"*.pth", "*.pyc", "*.so", ".pytest.ini", ".pytest.toml", "Pipfile", "Pipfile.lock", "__pycache__/", "conftest.py",
	"pdm.lock", "poetry.lock", "pyproject.toml", "pytest.ini", "pytest.toml", "requirements.txt", "setup.cfg",
	"sitecustomize.py", "tox.ini", "usercustomize.py", "uv.lock"}

// pythonTestModule accepts a pytest test module by pytest's default python_files.
func pythonTestModule(p string) bool {
	base := path.Base(p)
	return strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py"))
}

// pythonTestFile accepts a test module or a .py file under a tests directory.
func pythonTestFile(p string) bool {
	return pythonTestModule(p) || strings.HasSuffix(p, ".py") && (strings.HasPrefix(p, "tests/") || strings.Contains(p, "/tests/"))
}

type pythonInput Input

func (in pythonInput) validate() error {
	var ps problems
	ps.version(in.Version)
	var got string
	if json.Unmarshal(in.Language, &got) != nil || got != "python" {
		ps.add("language must be python")
	}
	Input(in).check(&ps)
	for _, name := range append([]string{in.RequiredTest}, in.BaselineTests...) {
		if !pythonTestModule(packageOf(name)) {
			ps.add("test %q must sit in a pytest test module (test_*.py or *_test.py)", name)
		}
	}
	for _, entry := range in.Implementation {
		if why := pythonImplementationProblem(entry); why != "" {
			ps.add("implementation entry %q %s (rule 7 (e))", entry, why)
		}
	}
	ps = append(ps, profileInputProblems(Input(in), pythonTestFile, pythonControl)...)
	return ps.err()
}

// DecodePythonInput reads the task input of a Python TDD task strictly.
func DecodePythonInput(raw []byte) (Input, error) {
	in, err := decode[pythonInput](KindTaskInput, raw)
	return Input(in), err
}
