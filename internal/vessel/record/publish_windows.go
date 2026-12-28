package record

import "golang.org/x/sys/windows"

// publishAtomic replaces dst with the staged file in one move that returns
// only after the move is flushed to the volume.
func publishAtomic(src, dst string) error {
	from, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
