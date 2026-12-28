package tdd

import "strings"

// jvmLocate gives the test file of the class of module whose file by name is named; problem says why none could be
// chosen, and err that a file could not be read.
type jvmLocate func(module, class, named string) (path, problem string, err error)

// jvmPlaces are the files of a run's reports, by their path.
type jvmPlaces struct {
	files     map[string]*VitestFile
	root, ext string
	locate    jvmLocate // nil keeps each class's file by name
}

func (p jvmPlaces) file(path string) *VitestFile {
	if p.files[path] == nil {
		p.files[path] = &VitestFile{Path: path}
	}
	return p.files[path]
}

// place is the file of class in module, with the problem that fails it, if any; no file for a name that is no class's.
func (p jvmPlaces) place(module, class string) (*VitestFile, string, error) {
	named, err := mavenPath(class, module+p.root, p.ext)
	if err != nil {
		return nil, err.Error(), nil
	}
	if p.locate == nil {
		return p.file(named), "", nil
	}
	found, problem, err := p.locate(module, class, named)
	if err != nil {
		return nil, "", err
	}
	return p.file(found), problem, nil
}

// fail adds reason to the error of f, once.
func (f *VitestFile) fail(reason string) {
	if !strings.Contains(f.Error, reason) {
		f.Error = strings.TrimPrefix(f.Error+"; "+reason, "; ")
	}
}
