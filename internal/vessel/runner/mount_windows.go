//go:build windows

package runner

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

// CheckMount requires that m.Path is an existing directory on the NTFS volume whose bare GUID is
// m.Source. The mountinfo argument is unused on Windows. Both queries use one read-only handle;
// any error or truncation fails closed and nothing is written.
func CheckMount(_ string, m Mount) error {
	fail := func(why string, err error) error {
		return fmt.Errorf("runner: mount check %s: %s: %w; refusing to write", m.Path, why, err)
	}
	if !filepath.IsAbs(m.Path) || m.FSType != "NTFS" || !bareGUID(m.Source) {
		return fail("config", fmt.Errorf("need absolute path, NTFS and bare volume GUID"))
	}
	p, err := windows.UTF16PtrFromString(m.Path)
	if err != nil {
		return fail("path", err)
	}
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	h, err := windows.CreateFile(p, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return fail("open", err)
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return fail("stat", err)
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return fail("stat", fmt.Errorf("not a directory"))
	}
	if err := checkVolumeFilesystem(h, m.FSType); err != nil {
		return fail("filesystem", err)
	}
	const volumeNameGUID uint32 = 1
	buf := make([]uint16, 32768)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), volumeNameGUID)
	if err != nil || n == 0 || n >= uint32(len(buf)) {
		return fail("volume", fmt.Errorf("final path failed or truncated: %v", err))
	}
	bs := string(rune(92))
	rest, ok := strings.CutPrefix(windows.UTF16ToString(buf[:n]), bs+bs+"?"+bs+"Volume{")
	if !ok || len(rest) < 37 || rest[36:37] != "}" || !strings.HasPrefix(rest[37:], bs) ||
		!bareGUID(rest[:36]) || !strings.EqualFold(rest[:36], m.Source) {
		return fail("volume", fmt.Errorf("not on volume %s", m.Source))
	}
	return nil
}

func checkVolumeFilesystem(h windows.Handle, want string) error {
	fs := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, nil, &fs[0], uint32(len(fs))); err != nil {
		return err
	}
	got := windows.UTF16ToString(fs)
	if !slices.Contains(fs, 0) || got != want {
		return fmt.Errorf("got %q, want %s", got, want)
	}
	return nil
}

// bareGUID reports whether s is a GUID in 8-4-4-4-12 hex form without braces.
func bareGUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		dash := i == 8 || i == 13 || i == 18 || i == 23
		if dash != (c == '-') || !dash && !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}
