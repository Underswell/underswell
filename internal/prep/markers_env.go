package prep

import (
	"errors"
	"strconv"

	"underswell/internal/hostarch"
)

// Requirement markers (PEP 508) are evaluated for the sandbox: CPython on linux, on the program's own architecture, at
// the project's Python version. A variable the sandbox does not fix, a version that is not a plain release or a marker
// that does not parse is ambiguous, and the list is refused rather than guessed (review of pytest-final4).

// markerValue is the value of a marker variable for the sandbox at python (3.12 or 3.12.4), and whether it is a version.
func markerValue(arch hostarch.Arch, name, python string) (string, bool, error) {
	switch name {
	case "os_name", "os.name":
		return "posix", false, nil
	case "sys_platform", "sys.platform":
		return "linux", false, nil
	case "platform_system", "platform.system":
		return "Linux", false, nil
	case "platform_machine", "platform.machine":
		return arch.Machine, false, nil
	case "platform_python_implementation", "platform.python_implementation", "python_implementation":
		return "CPython", false, nil
	case "implementation_name":
		return "cpython", false, nil
	case "extra":
		return "", false, nil
	case "python_version", "python_full_version", "implementation_version":
		v, ok := release(python, false)
		if !ok || len(v.n) < 2 {
			return "", true, errors.New("the Python version " + strconv.Quote(python) + " is not a release")
		}
		for len(v.n) < 3 {
			v.n = append(v.n, 0)
		}
		if name == "python_version" {
			v.n = v.n[:2]
		}
		return v.String(), true, nil
	}
	return "", false, errors.New("the marker variable " + quoted(name) + " is not fixed by the sandbox")
}
