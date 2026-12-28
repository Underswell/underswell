package winjob

import (
	"errors"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// procThreadAttributeJobList is PROC_THREAD_ATTRIBUTE_JOB_LIST.
const procThreadAttributeJobList = 0x2000d

// launchFlags creates the process suspended with an extended startup record.
const launchFlags = windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_SUSPENDED

// StartSuspended creates a suspended process that is a member of the job
// from creation. No handles are inherited. The caller owns the returned
// process and thread handles and resumes the thread when ready.
func (j *Job) StartSuspended(exe string, argv []string) (*windows.ProcessInformation, error) {
	return j.startSuspended(exe, argv, launchFlags, nil, nil, nil)
}

// startSuspended is the shared job-list creation path. A nil env inherits the
// parent environment and a nil dir inherits the parent directory. An empty
// std inherits no handle; else it binds stdin, stdout and stderr.
func (j *Job) startSuspended(exe string, argv []string, flags uint32, env, dir *uint16, std []windows.Handle) (*windows.ProcessInformation, error) {
	if exe == "" || len(argv) == 0 {
		return nil, errors.New("winjob: executable and argv are required")
	}
	if flags&windows.EXTENDED_STARTUPINFO_PRESENT == 0 || flags&windows.CREATE_SUSPENDED == 0 {
		return nil, errors.New("winjob: invalid creation flags")
	}
	app, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return nil, err
	}
	cmdLine, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(argv))
	if err != nil {
		return nil, err
	}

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
	if err := windows.CreateProcess(app, cmdLine, nil, nil, len(std) > 0, flags, env, dir, &si.StartupInfo, pi); err != nil {
		return nil, err
	}
	return pi, nil
}

// newJobStartupInfo returns a startup record valid until cleanup is called.
func newJobStartupInfo(job windows.Handle, std []windows.Handle) (*windows.StartupInfoEx, func(), error) {
	jobs := []windows.Handle{job}
	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		attrs.Delete()
		runtime.KeepAlive(jobs)
		runtime.KeepAlive(std)
	}
	si := new(windows.StartupInfoEx)
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.ProcThreadAttributeList = attrs.List()
	err = attrs.Update(procThreadAttributeJobList, unsafe.Pointer(&jobs[0]), unsafe.Sizeof(jobs[0]))
	if err == nil {
		err = bindStdio(si, attrs, std)
	}
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return si, cleanup, nil
}
