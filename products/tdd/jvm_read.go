package tdd

import (
	"errors"
	"os"
	"path"
	"strings"
)

// jvmLstat is what reading sources also needs from the host: whether a path is a regular file, not a symbolic link. A
// host that cannot say gives no readable source.
type jvmLstat interface {
	Regular(path string) (bool, error)
}

func (ObserverHost) Regular(path string) (bool, error) {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular(), err
}

// jvmLayout is the test root and the extension of the test files of a Surefire format.
func jvmLayout(format string) (root, ext string, ok bool) {
	switch format {
	case "surefire-java":
		return "src/test/java/", ".java", true
	case "surefire-kotlin":
		return "src/test/kotlin/", ".kt", true
	}
	return "", "", false
}

// jvmSource is a test file as it was before any step ran: its bytes, or why they could not be read.
type jvmSource struct {
	raw []byte
	err error
}

// jvmSources reads the test files of the listing in the -C tree, before any step: they are the committed bytes. A
// symbolic link is never followed and gives no source. Nil for a format of another profile.
func jvmSources(a ObserverArgs, sys ObserverSystem, tree []string) map[string]jvmSource {
	root, ext, ok := jvmLayout(a.Format)
	if !ok {
		return nil
	}
	sources := map[string]jvmSource{}
	for _, f := range tree {
		if _, ok := jvmModule(f, root); !ok || !strings.HasSuffix(f, ext) {
			continue
		}
		p := path.Join(a.Dir, f)
		regular, err := false, errors.New("the host cannot say whether "+f+" is a regular file")
		if host, ok := sys.(jvmLstat); ok {
			regular, err = host.Regular(p)
		}
		if err == nil && !regular {
			continue
		}
		var raw []byte
		if err == nil {
			raw, err = sys.ReadFile(p)
		}
		sources[f] = jvmSource{raw, err}
	}
	return sources
}
