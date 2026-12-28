package sourcedriver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The raw validation ("Exact container mounts and Git policy") that addendum (c) applies to every
// source read: before any Git command opens the project, its metadata is read without following a
// symlink and must be exactly the canonical bare repository the owner provisions. Nothing is
// normalized: a repository that differs is refused.

var (
	looseRef     = regexp.MustCompile(`^[0-9a-f]{40}\n$`)
	headContent  = regexp.MustCompile(`^(ref: refs/heads/[A-Za-z0-9_][A-Za-z0-9_./-]*|[0-9a-f]{40})\n$`)
	objectDir    = regexp.MustCompile(`^[0-9a-f]{2}$`)
	looseObject  = regexp.MustCompile(`^[0-9a-f]{38}$`)
	packFile     = regexp.MustCompile(`^pack-[0-9a-f]{40}\.(pack|idx|rev|bitmap|mtimes)$`)
	packedRefRow = regexp.MustCompile(`^(\^[0-9a-f]{40}|[0-9a-f]{40} refs/[^ ]+)$`)
	// shallowContent is Git's own list of the commits whose parents the repository does not hold: the
	// volume of a project that starts at its registered commit.
	shallowContent = regexp.MustCompile(`^([0-9a-f]{40}\n)+$`)
)

// shallowCap is the largest shallow file accepted.
const shallowCap = 1 << 20

// CanonicalConfig is the only local configuration a repository may hold, byte for byte: format 0,
// filemode true, bare true, as git init --bare writes it. It is the one constant (R1 item 1): what
// R1 writes, and what the raw validation, the writer and the export compare against; the sandbox
// package names it as sandbox.CanonicalConfig.
const CanonicalConfig = "[core]\n\trepositoryformatversion = 0\n\tfilemode = true\n\tbare = true\n"

// required are the entries a canonical repository always has, each with its type: true for a
// directory, false for a regular file.
var required = []struct {
	name string
	dir  bool
}{{"HEAD", false}, {"config", false}, {"objects", true}, {"refs", true}}

// ValidateSource refuses a project repository whose raw metadata is not canonical.
func ValidateSource(repo string) error {
	info, err := os.Lstat(repo)
	if err != nil {
		return fmt.Errorf("project repository: %w", err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return errors.New("project repository is a symlink")
	}
	if !info.IsDir() {
		return errors.New("project repository is not a directory")
	}
	for _, r := range required {
		info, err := os.Lstat(filepath.Join(repo, r.name))
		switch {
		case err != nil:
			return fmt.Errorf("required metadata %s is missing", r.name)
		case r.dir && !info.IsDir():
			return fmt.Errorf("required metadata %s is not a directory", r.name)
		case !r.dir && !info.Mode().IsRegular():
			return fmt.Errorf("required metadata %s is not a regular file", r.name)
		}
	}
	return filepath.WalkDir(repo, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == repo {
			return nil
		}
		rel, _ := filepath.Rel(repo, path)
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink", rel)
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file or directory", rel)
		}
		return checkEntry(path, rel, d.IsDir())
	})
}

func checkEntry(path, rel string, dir bool) error {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	switch parts[0] {
	case "HEAD":
		return checkContent(path, rel, dir, headContent)
	case "config":
		if dir {
			return unexpected(rel)
		}
		return checkConfig(path)
	case "shallow":
		if info, err := os.Lstat(path); err != nil || info.Size() > shallowCap {
			return fmt.Errorf("%s cannot be read or is larger than %d bytes", rel, shallowCap)
		}
		return checkContent(path, rel, dir, shallowContent)
	case "packed-refs":
		if dir {
			return unexpected(rel)
		}
		return checkPackedRefs(path)
	case "refs":
		if len(parts) > 1 && parts[1] == "replace" {
			return fmt.Errorf("replacement ref %s", rel)
		}
		if dir {
			return nil
		}
		return checkContent(path, rel, dir, looseRef)
	case "objects":
		return checkObjects(parts[1:], rel, dir)
	case "info":
		// git gc's server-info list is the one entry info/ may hold; grafts and the rest are refused.
		if (len(parts) == 1 && dir) || (len(parts) == 2 && !dir && parts[1] == "refs") {
			return nil
		}
	}
	return unexpected(rel)
}

func unexpected(rel string) error { return &UnexpectedMetadata{Path: rel} }

// UnexpectedMetadata is the raw validation's refusal of one entry it does not know, with the entry's
// path relative to the repository. Its text is the refusal's old text.
type UnexpectedMetadata struct{ Path string }

func (e *UnexpectedMetadata) Error() string { return "unexpected metadata " + e.Path }

// RefusedPathCap is the longest refused path a result carries.
const RefusedPathCap = 255

// refusedPathSegment is one path segment of the closed pattern: ASCII letters, digits, '.', '_' and
// '-', never "." or "..".
var refusedPathSegment = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// ValidRefusedPath is the closed pattern of a refused path, checked on both sides of the reader:
// relative, slash-separated segments of the closed set, at most RefusedPathCap bytes.
func ValidRefusedPath(rel string) bool {
	if rel == "" || len(rel) > RefusedPathCap {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "." || seg == ".." || !refusedPathSegment.MatchString(seg) {
			return false
		}
	}
	return true
}

// refusedPath is the valid refused path of a metadata refusal, or "".
func refusedPath(err error) string {
	var u *UnexpectedMetadata
	if errors.As(err, &u) && ValidRefusedPath(u.Path) {
		return u.Path
	}
	return ""
}

func checkContent(path, rel string, dir bool, pattern *regexp.Regexp) error {
	if dir {
		return unexpected(rel)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !pattern.Match(b) {
		return fmt.Errorf("%s does not hold a direct object id", rel)
	}
	return nil
}

// checkObjects accepts only loose objects, packs and the pack list of objects/info.
func checkObjects(parts []string, rel string, dir bool) error {
	switch {
	case len(parts) == 0:
		return nil
	case len(parts) == 1 && dir && (parts[0] == "info" || parts[0] == "pack" || objectDir.MatchString(parts[0])):
		return nil
	case len(parts) == 2 && !dir && parts[0] == "info" && (parts[1] == "packs" || parts[1] == "commit-graph"):
		return nil
	case len(parts) == 2 && !dir && parts[0] == "pack" && packFile.MatchString(parts[1]):
		return nil
	case len(parts) == 2 && !dir && objectDir.MatchString(parts[0]) && looseObject.MatchString(parts[1]):
		return nil
	}
	return unexpected(rel)
}

// checkConfig compares the whole file with the canonical bytes git writes for a bare
// repository: no normalization of spacing, case, order or comments.
func checkConfig(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if string(b) != CanonicalConfig {
		return errors.New("config is not the canonical local configuration")
	}
	return nil
}

func checkPackedRefs(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "# pack-refs with:"):
		case !packedRefRow.MatchString(line):
			return errors.New("packed-refs holds a line that is not a direct ref")
		case strings.Contains(line, " refs/replace/"):
			return errors.New("packed-refs holds a replacement ref")
		}
	}
	return nil
}
