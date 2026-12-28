package executor

import "golang.org/x/sys/windows"

// StartTime is the creation time of the process with this process number, as the raw
// FILETIME value, or 0 when the number is out of range or the process cannot be queried.
func StartTime(pid int) uint64 {
	if pid <= 0 || int64(pid) > 0xFFFFFFFF {
		return 0
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	return processCreationTime(h)
}

func processCreationTime(h windows.Handle) uint64 {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return 0
	}
	return uint64(creation.HighDateTime)<<32 | uint64(creation.LowDateTime)
}
