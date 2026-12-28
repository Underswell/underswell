package winjob

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// procThreadAttributeHandleList is PROC_THREAD_ATTRIBUTE_HANDLE_LIST.
const procThreadAttributeHandleList = 0x20002

// openStdio returns inheritable copies of a read-only NUL stdin and of the
// two caller files, in stdin, stdout, stderr order. The caller files stay
// open and the caller's. On error no copy is left open.
func openStdio(stdout, stderr *os.File) ([]windows.Handle, error) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		return nil, err
	}
	defer null.Close()
	var std []windows.Handle
	for _, f := range []*os.File{null, stdout, stderr} {
		h, err := inheritable(f)
		if err != nil {
			closeHandles(std)
			return nil, err
		}
		std = append(std, h)
	}
	return std, nil
}

// inheritable duplicates the handle of an open file as an inheritable
// handle with the same access. A closed file fails.
func inheritable(f *os.File) (windows.Handle, error) {
	rc, err := f.SyscallConn()
	if err != nil {
		return 0, err
	}
	var dup windows.Handle
	var dupErr error
	err = rc.Control(func(fd uintptr) {
		self := windows.CurrentProcess()
		dupErr = windows.DuplicateHandle(self, windows.Handle(fd), self, &dup, 0, true, windows.DUPLICATE_SAME_ACCESS)
	})
	if err != nil {
		return 0, err
	}
	return dup, dupErr
}

// bindStdio makes std the standard handles of the child and the only
// handles it inherits. An empty std binds nothing.
func bindStdio(si *windows.StartupInfoEx, attrs *windows.ProcThreadAttributeListContainer, std []windows.Handle) error {
	if len(std) == 0 {
		return nil
	}
	si.Flags |= windows.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = std[0], std[1], std[2]
	return attrs.Update(procThreadAttributeHandleList, unsafe.Pointer(&std[0]), uintptr(len(std))*unsafe.Sizeof(std[0]))
}
