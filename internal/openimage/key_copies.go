package openimage

import (
	"context"
	"strings"
)

// keyOwner is the part of a key volume's ssh configuration that says whose machine its copies are for.
// The Port line, only for another port than 22, stands between the two others: neither form is found in the other.
func keyOwner(host, user, port string) string {
	if port != "" {
		port = "  Port " + port + "\n"
	}
	return "  HostName " + host + "\n" + port + "  User " + user + "\n"
}

// KeyCopies names the projects without an image in keep whose key volume names the machine at address. unread says
// that a volume could not be read. Nothing is removed.
func (d Docker) KeyCopies(ctx context.Context, image, address string, keep map[string][]Image) (named []string, unread bool, err error) {
	user, host, port := SplitAddress(address)
	prefix := d.onVolume("")
	out, err := d.run(ctx, nil, "volume", "ls", "--quiet", "--filter", "name="+prefix)
	if err != nil {
		return nil, false, err
	}
	for _, volume := range strings.Fields(out) {
		project, ours := strings.CutPrefix(volume, prefix)
		if !ours || len(keep[project]) > 0 {
			continue
		}
		config, err := d.most(oneFile).run(ctx, nil, "run", "--rm", "--network=none", "--volume="+volume+":/v:ro", "--entrypoint=cat", image, "/v/config")
		if err != nil {
			unread = true
		} else if strings.Contains(config, keyOwner(host, user, port)) {
			named = append(named, project)
		}
	}
	return named, unread, nil
}
