package installcli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// loadWord reads a one-word record of dir: empty when there is none; a word pattern refuses is an error.
func loadWord(dir, file string, pattern *regexp.Regexp) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	word := strings.TrimSuffix(string(raw), newline)
	if !pattern.MatchString(word) {
		return "", fmt.Errorf("the %s record holds %q; underswell %s with a value replaces it", file, word, file)
	}
	return word, nil
}

// saveWord writes word and a newline as a record of dir, mode 0600, whole or not at all; empty removes it.
func saveWord(dir, file, word string) error {
	path := filepath.Join(dir, file)
	if word == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "."+file+".tmp")
	if err := os.WriteFile(tmp, []byte(word+newline), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
