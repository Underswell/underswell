package openrun

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (t *Tools) path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(t.dir, p)
}

func (t *Tools) list(path string) (string, error) {
	entries, err := os.ReadDir(t.path(path))
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for i, e := range entries {
		name := e.Name()
		if e.Type()&os.ModeSymlink != 0 {
			name += "@"
		} else if e.IsDir() {
			name += "/"
		}
		if out.Len()+len(name) > part {
			fmt.Fprintf(&out, "[%d more entries: list them with run]", len(entries)-i)
			break
		}
		out.WriteString(name + "\n")
	}
	return out.String(), nil
}

func (t *Tools) replace(p, old, new string) (string, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if n := strings.Count(string(data), old); old == "" || n != 1 {
		return "", fmt.Errorf("old must occur exactly once in %s; it occurs %d times", p, n)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		return "", err
	}
	return "replaced one occurrence in " + p, nil
}

// write replaces the file p; what it creates is the ordinary user's, so a command can change it.
func (t *Tools) write(p, content string) (string, error) {
	var made []string // p and the folders above it that do not exist yet
	for at := p; ; at = filepath.Dir(at) {
		if _, err := os.Lstat(at); err == nil || at == filepath.Dir(at) {
			break
		}
		made = append(made, at)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return "", err
	}
	if t.user != nil {
		uid, _ := strconv.Atoi(t.user.Uid)
		gid, _ := strconv.Atoi(t.user.Gid)
		for _, at := range made {
			if err := os.Lchown(at, uid, gid); err != nil {
				return "", err
			}
		}
	}
	return fmt.Sprintf("wrote %d bytes to %s", len(content), p), nil
}
