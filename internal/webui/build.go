package webui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"strings"
)

// Build is the identity of the console build served at /app/ (console v2 S1f; gap G6): the sha256 of its manifest, one
// line "<sha256 hex> <path>" per file under dist in path order (the form of sha256sum), so that a release record can
// name the same digest. Empty when the embedded files cannot be read. While a bundle is in use, it is that bundle's
// build, in the same form over the bundle's directory.
func Build() string {
	if b := inUse.Load(); b != nil {
		return b.build
	}
	return buildOf(assets)
}

func buildOf(files fs.FS) string {
	build, _, err := walkBuild(files, "dist", nil)
	if err != nil {
		return ""
	}
	return build
}

// walkBuild is Build's digest of the files under dir in fs.WalkDir's order (lexical in each directory), with each file's
// bytes by its path under dir. check, when set, sees every entry under dir before a file is read and may refuse it.
func walkBuild(files fs.FS, dir string, check func(name string, d fs.DirEntry) error) (string, map[string][]byte, error) {
	var m strings.Builder
	data := map[string][]byte{}
	err := fs.WalkDir(files, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		name := strings.TrimPrefix(p, dir+"/")
		if check != nil {
			if err := check(name, d); err != nil {
				return err
			}
		}
		if d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(files, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		data[name] = b
		fmt.Fprintln(&m, hex.EncodeToString(sum[:])+"  "+name)
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(m.String()))), data, nil
}
