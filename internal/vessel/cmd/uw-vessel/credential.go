package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"underswell/internal/vessel/runner"
)

func init() {
	commands["credential"] = func(args []string, out, errOut io.Writer) int { return fail(errOut, cmdCredential(args, out)) }
}

// cmdCredential is credential new (root): the token goes from this process into systemd-creds'
// stdin and from there into the encrypted file; only the id and the digest are printed.
func cmdCredential(args []string, out io.Writer) error {
	if len(args) != 1 || args[0] != "new" {
		return fmt.Errorf("usage: uw-vessel credential new")
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("credential new writes %s: run it with sudo", runner.CredentialFile)
	}
	if err := os.MkdirAll(filepath.Dir(runner.CredentialFile), 0o700); err != nil {
		return err
	}
	id, token, err := runner.NewToken()
	if err != nil {
		return err
	}
	argv := runner.EncryptArgv()
	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin, c.Stderr = strings.NewReader(token), os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("systemd-creds encrypt: %w", err)
	}
	if err := os.Chmod(runner.CredentialFile, 0o600); err != nil {
		return err
	}
	fmt.Fprintln(out, "token id", id)
	fmt.Fprintln(out, "digest", runner.TokenDigest(token))
	return nil
}
