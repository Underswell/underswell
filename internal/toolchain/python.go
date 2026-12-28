package toolchain

import (
	"path"
	"slices"
	"strings"
)

// pythonKeys are, per file, the TOML table and key that hold the Python version or specifier ("" is the top level).
var pythonKeys = map[string][][2]string{
	"pyproject.toml": {{"project", "requires-python"}, {"tool.poetry.dependencies", "python"}},
	"Pipfile":        {{"requires", "python_version"}, {"requires", "python_full_version"}},
	"uv.lock":        {{"", "requires-python"}},
	"poetry.lock":    {{"metadata", "python-versions"}},
	"pdm.lock":       {{"metadata", "requires_python"}},
}

func isPython(name string) bool {
	_, toml := pythonKeys[name]
	return toml || name == ".python-version" || name == "runtime.txt"
}

// readPython reads the Python version or specifier a file declares: the first line of .python-version, the
// python-X.Y.Z of runtime.txt, and the keys of pythonKeys. TOML is read by lines (a table header, then key = "value"
// or 'value'); another value form, such as an inline table, is refused.
func readPython(file string, data []byte) ([]Declared, error) {
	name, table := path.Base(file), ""
	var out []Declared
	for i, l := range strings.Split(string(data), nl) {
		l = strings.TrimSpace(l)
		k, v, ok := strings.Cut(l, "=")
		switch {
		case l == "" || strings.HasPrefix(l, "#"):
		case name == ".python-version" || name == "runtime.txt":
			if v, ok := strings.CutPrefix(l, "python-"); ok || name == ".python-version" {
				out = append(out, Declared{"python", "python", v, file, i + 1})
			}
			return out, nil
		case strings.HasPrefix(l, "["):
			table = strings.Trim(l, "[] ")
		case ok && slices.Contains(pythonKeys[name], [2]string{table, strings.TrimSpace(k)}):
			v = strings.TrimSpace(v)
			end := -1
			if v != "" && (v[0] == '"' || v[0] == 39) {
				end = strings.IndexByte(v[1:], v[0])
			}
			if end < 0 {
				return nil, &Refusal{"the Python version " + v, file, i + 1, "only a quoted version or specifier is read"}
			}
			out = append(out, Declared{"python", "python", v[1 : end+1], file, i + 1})
		}
	}
	return out, nil
}
