package prep

import (
	"context"
	"errors"
	"net/http"
	"os"

	"underswell/internal/proxy"
	"underswell/internal/toolchain"
)

// ToolsAllowlist is the tools proxy's allowlist: the distribution's hosts, and only for its one fetch.
func ToolsAllowlist(d toolchain.Dist) ([]byte, error) {
	var hosts []string
	for _, h := range d.Hosts {
		hosts = append(hosts, h+":443")
	}
	return proxy.DepsAllowlist(hosts)
}

// maxDist bounds a distribution archive (Gradle's all.zip is about 200 MB).
const maxDist = 512 << 20

// toolError is the tools step's error for d.
func toolError(d toolchain.Dist, err error) error {
	return errors.New("prep: the tools step of " + d.Tool + " " + d.Version + ": " + err.Error())
}

// FetchTool is the tools step's fetch in one process: StreamTool through c into a toolSink that writes the archive to
// the new file path, then the publisher's digest and the wrapper's distributionSha256Sum, project, when there is one,
// are checked (toolSink.verify). It gives the archive's sha256 to record; on a failure the file is removed. The tools
// step itself fetches in a container and keeps the same checks.
func FetchTool(ctx context.Context, c *http.Client, d toolchain.Dist, project, path string) (string, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	s, s256 := &toolSink{w: f}, ""
	if err = StreamTool(ctx, c, d, s); err == nil {
		s256, err = s.verify(d, f, project)
	}
	if err != nil {
		os.Remove(path)
		return "", toolError(d, err)
	}
	return s256, nil
}
