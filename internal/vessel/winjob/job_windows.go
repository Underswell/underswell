// Package winjob wraps a Windows job object that ends its processes on close.
package winjob

import (
	"errors"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrClosed reports an operation on a closed job.
var ErrClosed = errors.New("winjob: job is closed")

// Job is an unnamed job object configured to kill its processes on close.
type Job struct {
	mu sync.Mutex
	h  windows.Handle
}

type accounting struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}

// Open creates an unnamed, noninheritable job that kills on close and
// forbids breakaway.
func Open() (*Job, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	if err := setJobLimits(h); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &Job{h: h}, nil
}

func setJobLimits(h windows.Handle) error {
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	return err
}

// Assign places a process in the job.
func (j *Job) Assign(process windows.Handle) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.h == 0 {
		return ErrClosed
	}
	return windows.AssignProcessToJobObject(j.h, process)
}

// Active returns the number of active processes in the job. It fails unless
// the full basic accounting record is returned.
func (j *Job) Active() (uint32, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.h == 0 {
		return 0, ErrClosed
	}
	var info accounting
	var n uint32
	size := uint32(unsafe.Sizeof(info))
	if err := windows.QueryInformationJobObject(j.h, windows.JobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&info)), size, &n); err != nil {
		return 0, err
	}
	if n != size {
		return 0, errors.New("winjob: incomplete accounting information")
	}
	return info.ActiveProcesses, nil
}

// Close closes the job handle, ending every process still in the job.
func (j *Job) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.h == 0 {
		return ErrClosed
	}
	h := j.h
	j.h = 0
	return windows.CloseHandle(h)
}
