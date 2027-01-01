package installcli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

// checkedScript is the install.sh of release next, read from address and equal to its SHA256SUMS line.
// It goes to sh on its standard input: no file is written.
func checkedScript(ctx context.Context, env Env, address, running, next string) (string, error) {
	var got [2]string
	for i, name := range []string{"SHA256SUMS", "install.sh"} {
		res, err := env.Runner.Run(ctx, Cmd{Name: "curl", Args: []string{"-fsSL", "--proto", "=https", "--proto-redir", "=https",
			"--max-time", "60", "--max-filesize", "1048576", address + "/" + name}})
		switch {
		case err != nil:
			return "", fmt.Errorf("curl could not be run: %w; nothing was changed", err)
		case slices.Contains(curlUnreachable, res.Exit):
			return "", unreachable(res)
		case res.Exit != 0:
			return "", fmt.Errorf("%s of %s could not be downloaded (%s): nothing was changed; %s still runs", name, next, lastLine(res.Stderr), running)
		}
		got[i] = res.Stdout
	}
	sums, script := got[0], got[1]
	var listed []string
	for _, line := range strings.Split(sums, newline) {
		if sum, name, ok := strings.Cut(line, "  "); ok && name == "install.sh" && sha256Pattern.MatchString(sum) {
			listed = append(listed, sum)
		}
	}
	sum := sha256.Sum256([]byte(script))
	if len(listed) != 1 || listed[0] != hex.EncodeToString(sum[:]) {
		return "", fmt.Errorf("the download of %s is not the one its SHA256SUMS lists (install.sh): it was not run and nothing was changed; "+
			"run underswell upgrade again, and if it says the same, do not install %s", next, next)
	}
	return script, nil
}
