package prep

import (
	"encoding/base64"
	"os"
	"path/filepath"
)

// probeHeader is the exact value of the Authorization header of the request's credential kind; none has none.
func probeHeader(q ProbeRequest) string {
	switch q.Kind {
	case "basic":
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(q.User+":"+q.Secret))
	case "token":
		return "Bearer " + q.Secret
	}
	return ""
}

// writeProbeFiles renders the request's CA and credential onto the container's tmpfs under root/probe, directory 0700,
// files 0600; the client reads them from there. The credential file holds the exact value of the Authorization header.
func writeProbeFiles(root string, q ProbeRequest) (ca, auth string, err error) {
	dir := filepath.Join(root, "probe")
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	ca, auth = filepath.Join(dir, "ca.pem"), filepath.Join(dir, "authorization")
	for p, c := range map[string]string{ca: q.CA, auth: probeHeader(q)} {
		if err = os.WriteFile(p, []byte(c), 0o600); err == nil {
			err = os.Chmod(p, 0o600)
		}
		if err != nil {
			return "", "", err
		}
	}
	return ca, auth, nil
}
