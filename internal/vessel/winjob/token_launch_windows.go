package winjob

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// StartSuspendedAsUserIO creates a suspended process as the token user that
// is a member of the job from creation. The token is borrowed: it is checked
// with CheckJobToken for expectedSID and never closed. dir must be absolute
// and env replaces the parent environment. Stdin is NUL; stdout and stderr
// are open files that stay the caller's. The caller owns the returned
// process and thread handles and resumes the thread when ready.
func (j *Job) StartSuspendedAsUserIO(token windows.Token, expectedSID, exe string, argv []string, dir string, env []string, stdout, stderr *os.File) (*windows.ProcessInformation, error) {
	if err := CheckJobToken(token, expectedSID); err != nil {
		return nil, err
	}
	if exe == "" || len(argv) == 0 {
		return nil, errors.New("winjob: executable and argv are required")
	}
	if !filepath.IsAbs(dir) {
		return nil, errors.New("winjob: working directory must be absolute")
	}
	if err := checkTokenOutputs(stdout, stderr); err != nil {
		return nil, err
	}
	app, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return nil, err
	}
	cmdLine, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(argv))
	if err != nil {
		return nil, err
	}
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	block, err := environmentBlock(env)
	if err != nil {
		return nil, err
	}
	std, err := openStdio(stdout, stderr)
	if err != nil {
		return nil, err
	}
	defer closeHandles(std)

	j.mu.Lock()
	defer j.mu.Unlock()
	if j.h == 0 {
		return nil, ErrClosed
	}
	si, cleanup, err := newJobStartupInfo(j.h, std)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	pi := new(windows.ProcessInformation)
	if err := windows.CreateProcessAsUser(token, app, cmdLine, nil, nil, true, launchFlags|windows.CREATE_UNICODE_ENVIRONMENT, &block[0], cwd, &si.StartupInfo, pi); err != nil {
		return nil, err
	}
	return pi, nil
}

func checkTokenOutputs(stdout, stderr *os.File) error {
	for _, f := range []*os.File{stdout, stderr} {
		if f == nil || windows.Handle(f.Fd()) == windows.InvalidHandle {
			return errors.New("winjob: stdout and stderr must be open files")
		}
	}
	return nil
}
