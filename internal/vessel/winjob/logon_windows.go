package winjob

import (
	"errors"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procLogonUserW = windows.NewLazySystemDLL("advapi32.dll").NewProc("LogonUserW")

// LogonJobToken logs on a local account with a batch logon and returns its
// primary token after CheckJobToken accepts it for expectedSID. The password
// must be NUL-terminated UTF-16 without interior NULs; it is consumed and
// cleared on every return. The caller owns and must close a returned token.
func LogonJobToken(user string, password []uint16, expectedSID string) (windows.Token, error) {
	defer clear(password)
	if user == "" {
		return 0, errors.New("winjob: empty user")
	}
	n := len(password)
	if n == 0 || password[n-1] != 0 || slices.Contains(password[:n-1], 0) {
		return 0, errors.New("winjob: password must be NUL-terminated without interior NUL")
	}
	u, err := windows.UTF16PtrFromString(user)
	if err != nil {
		return 0, err
	}
	d, err := windows.UTF16PtrFromString(".")
	if err != nil {
		return 0, err
	}
	var token windows.Token
	r, _, e := procLogonUserW.Call(
		uintptr(unsafe.Pointer(u)),
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(&password[0])),
		4, // LOGON32_LOGON_BATCH
		0, // LOGON32_PROVIDER_DEFAULT
		uintptr(unsafe.Pointer(&token)),
	)
	if r == 0 {
		if errno, ok := e.(windows.Errno); ok && errno != 0 {
			return 0, errno
		}
		return 0, errors.New("winjob: logon failed")
	}
	return validateLogonToken(token, expectedSID)
}

func validateLogonToken(token windows.Token, expectedSID string) (windows.Token, error) {
	if err := CheckJobToken(token, expectedSID); err != nil {
		token.Close()
		return 0, err
	}
	return token, nil
}
