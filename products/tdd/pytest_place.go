package tdd

import "strings"

// pytestSameFile says two paths can be one file seen from two folders: rootdir-relative and run-folder-relative.
func pytestSameFile(a, b string) bool {
	return a == b || strings.HasSuffix(a, "/"+b) || strings.HasSuffix(b, "/"+a)
}

// pytestPlace is the file a case is named in and the titles before and with its function: by its file attribute when
// classname starts with that file's module, else by its property under the run folder root. A property naming a file
// outside that folder, or another file than the one classname was read as, fails the case: it is never counted there.
func pytestPlace(c JUnitCase, values []string, root string) (file string, titles []string, ok bool) {
	module := strings.ReplaceAll(strings.TrimSuffix(c.File, ".py"), "/", ".")
	rest, cut := strings.CutPrefix(c.ClassName, module)
	name := c.Name
	if strings.HasSuffix(c.File, ".py") && cut && (rest == "" || strings.HasPrefix(rest, ".")) {
		if at, _, has, outside := pytestCollectedAt(values, root); outside || has && !pytestSameFile(at, c.File) {
			return "", nil, false
		}
		file, ok = c.File, true
		if rest != "" {
			titles = strings.Split(rest[1:], ".")
		}
	} else {
		var parts []string
		if file, parts, ok, _ = pytestCollectedAt(values, root); !ok {
			return "", nil, false
		}
		titles, name = parts[:len(parts)-1], parts[len(parts)-1]
	}
	if i := strings.Index(name, "["); i > 0 {
		return file, append(titles, name[:i], name[i:]), true
	} else if n := len(titles); i == 0 && n > 0 && pytestFunction.MatchString(titles[n-1]) {
		// a class named like a function, with a name that is only "[id]", would read as a case of a function
		titles[n-1] += name
		return file, titles, true
	}
	return file, append(titles, name), true
}
