package installcli

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"underswell/internal/models"
	"underswell/internal/opencoderun"
)

// openCodeGitignore is the CLI's own ignore file for its configuration directory, with no
// newline after the last name: a heredoc in a Dockerfile would add one.
var openCodeGitignore = strings.Join([]string{"node_modules", "package.json", "package-lock.json", "bun.lock", ".gitignore"}, newline)

// contextFile is one file of a build context.
type contextFile struct {
	name string
	data []byte
}

// contextFiles are the files p's Dockerfile copies from its build context, in the order of the
// context: the two configurations, the one-model catalog and the ignore file of the opencode
// identity image (images/identity/opencode.json, opencode-models.json and opencode-gitignore).
// The other providers copy none.
func contextFiles(p provider) ([]contextFile, error) {
	if p.Name != "opencode" {
		return nil, nil
	}
	config, err := opencoderun.Config(models.OpenCodeLadder()[0])
	if err != nil {
		return nil, err
	}
	open, err := opencoderun.OpenConfig(models.OpenCodeLadder()[0])
	if err != nil {
		return nil, err
	}
	catalog, err := opencoderun.Catalog()
	if err != nil {
		return nil, err
	}
	return []contextFile{{"opencode.json", config}, {"opencode-open.json", open}, {"opencode-models.json", catalog}, {"opencode-gitignore", []byte(openCodeGitignore)}}, nil
}

// filesTag is the end of an identity tag that names the context files: the first 12 hex digits
// of the SHA-256 over their bytes in order, so another configuration is another image.
func filesTag(p provider) string {
	files, err := contextFiles(p)
	if err != nil || len(files) == 0 {
		return ""
	}
	sum := sha256.New()
	for _, f := range files {
		sum.Write(f.data)
	}
	return "-" + hex.EncodeToString(sum.Sum(nil))[:12]
}

// contextTar is an archive of the files, built in memory: the same files give the same bytes,
// and nothing of this machine is in it.
func contextTar(files []contextFile) (string, error) {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, f := range files {
		head := &tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.data)), ModTime: time.Unix(0, 0)}
		if err := w.WriteHeader(head); err != nil {
			return "", err
		}
		if _, err := w.Write(f.data); err != nil {
			return "", err
		}
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// buildInput is what a build of p's identity image reads on its standard input: the Dockerfile
// alone for claude and codex, an archive of the Dockerfile and the context files for opencode.
func buildInput(m Images, p provider) (string, error) {
	text, err := dockerfile(m, p)
	if err != nil {
		return "", err
	}
	files, err := contextFiles(p)
	if err != nil || len(files) == 0 {
		return text, err
	}
	return contextTar(append([]contextFile{{"Dockerfile", []byte(text)}}, files...))
}
