package openimage

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// caseFile is the file that the case names, "" when it names none; fits is false when its file, package or class
// contradicts the asked file. Paths are compared folder by folder from the end. Vitest writes the file as the class.
func caseFile(c Case, file string) (said string, fits bool) {
	file = path.Clean(filepath.ToSlash(file))
	ext, its := path.Ext(file), path.Ext(c.Class)
	script := func(e string) bool { return e != ".rb" && slices.Contains(wordy, e) }
	said = c.File
	if said == "" && !strings.Contains(c.Class, " ") && (ext != "" && its == ext || script(ext) && script(its)) {
		said = c.Class
	}
	if said != "" {
		said = strings.TrimLeft(path.Clean(said), "./")
		return said, said == file || strings.HasSuffix(said, "/"+file) || strings.HasSuffix(file, "/"+said)
	}
	dirs, stem := strings.Split(file, "/"), strings.TrimSuffix(path.Base(file), ext)
	dirs = dirs[:len(dirs)-1]
	switch {
	case c.Class == "" && ext != ".rs":
	case ext == ".go": // the class is the package's path; the root package's name is not known here
		return "", len(dirs) == 0 || path.Base(c.Class) == dirs[len(dirs)-1]
	case ext == ".py", ext == ".rb" && strings.Contains(c.Class, "."): // the class holds the module's path
		parts := strings.Split(c.Class, ".")
		i := slices.Index(parts, stem)
		for d := len(dirs) - 1; d >= 0 && i > 0; d-- {
			if i--; parts[i] != dirs[d] {
				return "", false
			}
		}
		return "", i >= 0
	case ext == ".java", ext == ".kt", ext == ".cs", ext == ".php": // the class is named as its file
		outer, _, _ := strings.Cut(c.Class, "$")
		parts := strings.FieldsFunc(outer, func(r rune) bool { return r == '.' || r == '\\' || r == '+' })
		root := max(slices.Index(dirs, "java"), slices.Index(dirs, "kotlin")) // below it the folders are the package
		return "", len(parts) > 0 && parts[len(parts)-1] == stem &&
			(root < 0 || slices.Equal(parts[:len(parts)-1], dirs[root+1:]))
	case ext == ".rs" && stem != "lib" && stem != "main" && stem != "mod": // the module's path holds the file's name
		return "", slices.Contains(strings.Split(plain(c.Class+"."+c.Name), "."), stem)
	}
	return "", true
}
