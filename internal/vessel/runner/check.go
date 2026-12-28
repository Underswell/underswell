package runner

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/wire"
)

var connRE = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$")

// Check refuses a configuration the runner cannot use safely.
func (c Config) Check() error {
	u, err := url.Parse(c.ServerURL)
	switch {
	case !connRE.MatchString(c.ConnID):
		return errors.New("runner: ConnID must be a short lower-case name")
	case err != nil || u.Scheme != "http" || u.Host == "" || u.Path != "":
		return errors.New("runner: ServerURL must be http://<host>:<port>")
	case !filepath.IsAbs(c.DataRoot) || !filepath.IsAbs(c.Mount.Path) || !within(c.DataRoot, c.Mount.Path):
		return errors.New("runner: DataRoot must be an absolute path on the Mount path")
	}
	for _, d := range filepath.SplitList(c.Path) {
		if !filepath.IsAbs(d) {
			return errors.New("runner: every Path entry must be absolute")
		}
	}
	for k := range c.JobEnv {
		if wire.ReservedEnv(k) {
			return fmt.Errorf("runner: JobEnv may not set %s", k)
		}
	}
	if _, err := executor.PairForRole(c.Role); err != nil {
		return errors.New("runner: Role must be empty or verify")
	}
	return c.checkHostRecord()
}

func within(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !filepath.IsAbs(rel) && (len(rel) < 3 || rel[:3] != "../")
}
