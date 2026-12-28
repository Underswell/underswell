package installcli

import (
	"fmt"
	"strings"
)

// The binaries of the application image the drain check names.
const (
	serverPath = "/usr/local/bin/underswell"
	checkPath  = "/usr/local/bin/uw-drain-check"
)

// drainManifest is uw-drain-check's reviewed release manifest (internal/draincheck), filled with the
// simple installation's values. It holds no secret: the reader's password stays in its file of the
// secrets volume.
type drainManifest struct {
	Schema      string `json:"schema"`
	Scope       string `json:"scope"`
	CheckDigest string `json:"check_digest"`
	OldDigest   string `json:"old_digest"`
	NewDigest   string `json:"new_digest"`
	OldUnit     string `json:"old_unit"`
	Cluster     struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Database string `json:"database"`
	} `json:"cluster"`
	Daemon             string `json:"daemon"`
	Workflow           string `json:"workflow"`
	Q4                 string `json:"q4"`
	ExecutionUIDs      []int  `json:"execution_uids"`
	ReaderPasswordFile string `json:"reader_password_file"`
}

// imageSums are the SHA-256 of files of an image, read in a one-shot container with no network.
func imageSums(u *upgradeRun, image string, paths ...string) ([]string, error) {
	res, err := must(u.ctx, u.env.Runner, "read the binaries of "+image, docker(append([]string{"run", "--rm", "--network=none",
		"--entrypoint=sha256sum", image}, paths...)...))
	if err != nil {
		return nil, err
	}
	var sums []string
	for _, line := range strings.Split(strings.TrimSpace(res.Stdout), newline) {
		if f := strings.Fields(line); len(f) == 2 && sha256Pattern.MatchString(f[0]) {
			sums = append(sums, f[0])
		}
	}
	if len(sums) != len(paths) {
		return nil, fmt.Errorf("the binaries of %s could not be read", image)
	}
	return sums, nil
}
