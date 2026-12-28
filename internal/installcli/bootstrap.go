package installcli

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"underswell/internal/hostarch"
)

// bootstrap moves a command install.sh placed as a file into its release folder and links it: the folder's release.txt,
// images.txt and SHA256SUMS are written from what the command's version says. A command older than the schema line runs
// on the database's version: no command before this one migrated an existing database (uw-setup migrates only a new
// one), so the version it finds is the one that release runs on, the one a rollback returns to. A command older than B1
// also lists the language profile images it starts on (image profile NAME: ref): they are kept in images.txt as
// uw-sandbox-NAME, as a release of that layout places them, so a rollback to it holds the saved selection's image.
// Nothing is moved unless the copy has the command's SHA-256.
func bootstrap(ctx context.Context, env Env) error {
	res, err := env.Runner.Run(ctx, Cmd{Name: env.Link, Args: []string{"version"}})
	if err != nil || res.Exit != 0 {
		return fmt.Errorf("%s version did not answer: it cannot be moved into a release folder", env.Link)
	}
	var v, schema string
	var images, profiles []string
	said := map[string]bool{}
	for _, line := range strings.Split(res.Stdout, newline) {
		f := strings.Fields(line)
		switch {
		case len(f) == 2 && f[0] == "underswell":
			v = f[1]
		case len(f) == 2 && f[0] == "release":
			said[f[1]] = true
		case len(f) == 2 && f[0] == "schema":
			schema = f[1]
		case len(f) == 4 && f[0] == "image" && f[1] == "profile":
			if name, ref, ok := profileLine(f); ok {
				profiles = append(profiles, "uw-sandbox-"+name+" "+ref+" -")
			}
		case len(f) == 3 && f[0] == "image" && f[1] != "profile" && f[1] != "identity:" && strings.Contains(f[2], "@"):
			images = append(images, f[2])
		case len(f) == 4 && f[0] == "image" && f[1] != "profile":
			images = append(images, f[3])
		}
	}
	if !versionPattern.MatchString(v) || (len(images) != len(imageNames) && len(images) != 7) {
		return fmt.Errorf("%s names no release, schema and seven images: install its release again", env.Link)
	}
	if schema == "" {
		n, err := readDBVersion(ctx, env)
		if err == nil && n < 1 {
			err = fmt.Errorf("the database is at %d", n)
		}
		if err != nil {
			return fmt.Errorf("%s names no schema, and %w: run underswell up, then this again", env.Link, err)
		}
		schema = strconv.Itoa(n)
	}
	dir := releaseDir(env, v)
	// What the folder states for this same command, read before it is written over.
	has, _ := readPlaced(dir)
	if env.placeIn != "" { // only read: nothing is written into the installation, also not through a link
		dir = env.placeIn
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := os.ReadFile(env.Link)
	if err != nil {
		return err
	}
	lines := []string{}
	for i, image := range images {
		lines = append(lines, imageNames[i]+" "+image+" -")
	}
	lines = append(lines, profiles...)
	release := "VERSION=" + v + newline + "SCHEMA=" + schema + newline + "BOOTSTRAP=yes" + newline
	for _, key := range releaseFacts {
		if said[key+"=yes"] || has.Text[key] == "yes" && has.Command == fmt.Sprintf("%x", sha256.Sum256(raw)) {
			release += key + "=yes" + newline
		}
	}
	files := [][2]string{{"underswell", string(raw)}, {"images.txt", strings.Join(lines, newline) + newline},
		{"release.txt", release}}
	sums := ""
	for i, f := range files {
		mode := os.FileMode(0o644)
		if i == 0 {
			mode = 0o755
		}
		if err := os.WriteFile(filepath.Join(dir, f[0]), []byte(f[1]), mode); err != nil {
			return err
		}
		sum, err := fileSHA256(filepath.Join(dir, f[0]))
		if err != nil {
			return err
		}
		sums += sum + "  " + listedFiles(hostarch.Here)[i][1] + newline
	}
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sums), 0o644); err != nil {
		return err
	}
	if want, err := fileSHA256(env.Link); err != nil || !strings.HasPrefix(sums, want+"  ") {
		return fmt.Errorf("the copy of %s in %s does not have its SHA-256: nothing was moved", env.Link, dir)
	}
	if env.placeIn != "" {
		return nil
	}
	return switchLink(env.Link, filepath.Join(dir, "underswell"))
}
