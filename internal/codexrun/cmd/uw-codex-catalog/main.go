// Command uw-codex-catalog writes the stripped catalog of the Codex identity image: it reads the
// pinned CLI's bundled catalog (`codex debug models --bundled`) on stdin and writes
// codexrun.Catalog of every proposed model on stdout. The image build runs it offline.
package main

import (
	"fmt"
	"io"
	"os"

	"underswell/internal/codexrun"
	"underswell/internal/models"
)

func run(in io.Reader, out io.Writer) error {
	bundled, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	cat, err := codexrun.Catalog(bundled, models.CodexProposed())
	if err != nil {
		return err
	}
	_, err = out.Write(append(cat, '\n'))
	return err
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "uw-codex-catalog: %v\n", err)
		os.Exit(1)
	}
}
