package runner

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"underswell/internal/vessel/winjob"
)

func init() { windowsResolveProbe = checkWindowsResolveCensus }

// windowsAdministratorsSID is BUILTIN\Administrators.
const windowsAdministratorsSID = "S-1-5-32-544"

// golang.org/x/sys/windows has no WTS process enumeration wrapper.
var (
	modWTSAPI32                = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSEnumerateProcessesW = modWTSAPI32.NewProc("WTSEnumerateProcessesW")
	procWTSFreeMemory          = modWTSAPI32.NewProc("WTSFreeMemory")
)

// wtsProcessInfo is WTS_PROCESS_INFOW.
type wtsProcessInfo struct {
	SessionID   uint32
	ProcessID   uint32
	ProcessName *uint16
	UserSid     *windows.SID
}

// checkWindowsResolveCensus is the native resolve probe: the caller's token must hold
// Administrators enabled and not deny-only; the configured credential must log on the configured
// job SID (winjob.ReadJobToken, strict token policy), and the owned token is closed at once; then
// the local process census must show no process of the job SID. It grants or enables nothing and
// returns no credential content.
func checkWindowsResolveCensus(c Config) error {
	if c.WindowsJobSID == "" || c.WindowsJobCredentialFile == "" {
		return errors.New("windows job identity not configured")
	}
	if err := requireWindowsAdministrators(); err != nil {
		return err
	}
	tok, err := winjob.ReadJobToken(c.WindowsJobCredentialFile, c.WindowsJobSID)
	if err != nil {
		return fmt.Errorf("job token: %w", err)
	}
	if err := tok.Close(); err != nil {
		return fmt.Errorf("job token close: %w", err)
	}
	return windowsSIDCensus(c.WindowsJobSID)
}

// requireWindowsAdministrators refuses unless the process token lists Administrators as an
// enabled group that is not deny-only (a filtered UAC token or a service account refuses).
func requireWindowsAdministrators() error {
	groups, err := windows.GetCurrentProcessToken().GetTokenGroups()
	if err != nil {
		return fmt.Errorf("process token groups: %w", err)
	}
	for _, g := range groups.AllGroups() {
		if g.Sid.String() == windowsAdministratorsSID &&
			g.Attributes&windows.SE_GROUP_ENABLED != 0 && g.Attributes&windows.SE_GROUP_USE_FOR_DENY_ONLY == 0 {
			return nil
		}
	}
	return errors.New("windows census requires an enabled Administrators token")
}

// windowsSIDCensus enumerates the local processes with their owner SIDs (WTSEnumerateProcessesW,
// level 1) and reduces the rows for target: occupied, unavailable or partial refuses. The buffer
// is owned here and freed with WTSFreeMemory before return.
func windowsSIDCensus(target string) error {
	if err := procWTSEnumerateProcessesW.Find(); err != nil {
		return fmt.Errorf("windows process census unavailable: %w", err)
	}
	if err := procWTSFreeMemory.Find(); err != nil {
		return fmt.Errorf("windows process census unavailable: %w", err)
	}
	var info *wtsProcessInfo
	var count uint32
	ok, _, e := procWTSEnumerateProcessesW.Call(0, 0, 1, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&count)))
	if info != nil {
		defer procWTSFreeMemory.Call(uintptr(unsafe.Pointer(info)))
	}
	if ok == 0 {
		return fmt.Errorf("windows process census unavailable: %w", e)
	}
	if info == nil || count == 0 {
		return errors.New("windows process census unavailable: no rows")
	}
	pids := make([]uint32, 0, count)
	sids := make([]string, 0, count)
	for _, row := range unsafe.Slice(info, count) {
		sid := ""
		if row.UserSid != nil {
			if !row.UserSid.IsValid() {
				return fmt.Errorf("windows process census is partial: process %d has an invalid owner SID", row.ProcessID)
			}
			sid = row.UserSid.String()
		}
		pids = append(pids, row.ProcessID)
		sids = append(sids, sid)
	}
	return new(Runner).windowsCensusRowsClear(target, pids, sids)
}
