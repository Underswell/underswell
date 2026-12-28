package openimage

// What never goes into a commit that Underswell makes: the first one of a folder without Git, and the new files
// of the ones that save a turn's work.

import (
	"bufio"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// installedDir is what a package manager writes: never a project's own file, and full of symbolic links.
const installedDir = "node_modules"

// Installed says that file is in such a folder.
func Installed(file string) bool { return slices.Contains(strings.Split(file, "/"), installedDir) }

// ShortLeft names a whole installed folder once, not its files.
func ShortLeft(file string) string {
	parts := strings.Split(file, "/")
	if i := slices.Index(parts, installedDir); i >= 0 {
		return strings.Join(parts[:i+1], "/") + "/"
	}
	return file
}

// UsualOutput are the build output folders that are left out of a folder without ignore rules, at any depth. Other
// names (build, dist, bin, obj, vendor) hold sources in some projects: only the agent's "output" says what they are.
var UsualOutput = []string{".venv", "__pycache__", "target"}

// OutputFile is the output folder that holds file, "" for none. A name with a slash is a path from the top.
func OutputFile(file string, output []string) string {
	parts := strings.Split(file, "/")
	for i := range len(parts) - 1 {
		prefix := strings.Join(parts[:i+1], "/")
		if slices.Contains(output, prefix) || slices.Contains(UsualOutput, parts[i]) && len(output) > 0 {
			return prefix + "/"
		}
	}
	return ""
}

// SecretFile says that the file at full stays out. The examples of an environment file are what a clean clone needs.
func SecretFile(full string) bool {
	base := strings.ToLower(filepath.Base(full))
	switch base {
	case ".env.example", ".env.sample", ".env.dist", ".env.template":
		return false
	}
	ext := path.Ext(base)
	return strings.HasPrefix(base, ".env") || strings.HasPrefix(base, "id_") && ext == "" && privateKey(full) ||
		ext == ".pem" || ext == ".key" || ext == ".pfx"
}

// privateKey says that the first line of the file is a private key's header.
func privateKey(full string) bool {
	f, err := os.Open(full)
	if err != nil {
		return false
	}
	defer f.Close()
	line, _ := bufio.NewReader(io.LimitReader(f, 200)).ReadString('\n')
	return strings.HasPrefix(line, "-----BEGIN ") && strings.Contains(line, "PRIVATE KEY")
}

// OutputNames are the folders that the field output of project.json names, as paths in the folder.
func OutputNames(output []string) map[string]bool {
	names := map[string]bool{}
	for _, line := range output {
		for _, word := range strings.Fields(line) {
			word = strings.Trim(word, "`'\"()[],;:")
			word = strings.TrimPrefix(strings.TrimPrefix(word, ProjectDir+"/"), "./")
			word = strings.TrimSuffix(strings.TrimSuffix(word, "."), "**")
			names[strings.TrimSuffix(strings.TrimSuffix(word, "/*"), "/")] = true
		}
	}
	return names
}
