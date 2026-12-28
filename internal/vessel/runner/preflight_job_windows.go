package runner

import (
	"errors"
	"fmt"

	"underswell/internal/vessel/winjob"
)

// checkWindowsPreflightJobObject proves the Windows job boundary without launching anything: the
// configured credential must log on the configured job SID under the strict token policy, the
// owned token is closed at once, and a fresh Job Object must open and close. Any error fails the
// preflight line; no token or handle outlives the call and no credential content is returned.
func checkWindowsPreflightJobObject(c Config) error {
	if c.WindowsJobSID == "" || c.WindowsJobCredentialFile == "" {
		return errors.New("windows job identity not configured")
	}
	tok, err := winjob.ReadJobToken(c.WindowsJobCredentialFile, c.WindowsJobSID)
	if err != nil {
		return fmt.Errorf("job token: %w", err)
	}
	if err := tok.Close(); err != nil {
		return fmt.Errorf("job token close: %w", err)
	}
	job, err := winjob.Open()
	if err != nil {
		return fmt.Errorf("job object: %w", err)
	}
	if err := job.Close(); err != nil {
		return fmt.Errorf("job object close: %w", err)
	}
	return nil
}
