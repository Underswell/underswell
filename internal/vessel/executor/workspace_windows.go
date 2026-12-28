package executor

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

var errWorkspaceNotDirectory = errors.New("executor: workspace is not an existing directory")

// prepareWindowsWorkspace gives the validated job SID modify rights, without WRITE_DAC or
// WRITE_OWNER, on the existing workspace directory only. The DACL is protected and inheritable,
// so present descendants and later HOME and TMP inherit it. The runtime service SID, SYSTEM
// and Administrators keep full control. Parent directories are never changed.
func prepareWindowsWorkspace(workspace, jobSID string) error {
	fi, err := os.Lstat(workspace)
	if err != nil || !fi.IsDir() {
		return errors.Join(errWorkspaceNotDirectory, err)
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := workspaceDescriptor(u.User.Sid.String(), jobSID)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(workspace, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}
