package winjob

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CheckJobToken verifies a borrowed token before it is used for a job. The
// token must be a valid primary token whose user is expectedSID, distinct
// from the caller, not elevated and without Administrators membership. The
// token is only queried; it stays open and owned by the caller.
func CheckJobToken(token windows.Token, expectedSID string) error {
	if token == 0 || windows.Handle(token) == windows.InvalidHandle {
		return errors.New("winjob: invalid token")
	}
	var typ, n uint32
	if err := windows.GetTokenInformation(token, windows.TokenType, (*byte)(unsafe.Pointer(&typ)), uint32(unsafe.Sizeof(typ)), &n); err != nil {
		return err
	}
	if typ != windows.TokenPrimary {
		return errors.New("winjob: token is not primary")
	}
	want, err := windows.StringToSid(expectedSID)
	if err != nil || !want.IsValid() {
		return errors.New("winjob: invalid expected SID")
	}
	userSID, err := tokenUserSID(token)
	if err != nil {
		return err
	}
	if !userSID.Equals(want) {
		return errors.New("winjob: token user does not match expected SID")
	}
	callerSID, err := tokenUserSID(windows.GetCurrentProcessToken())
	if err != nil {
		return err
	}
	if callerSID.Equals(want) {
		return errors.New("winjob: token user is the caller")
	}
	var elevated uint32
	if err := windows.GetTokenInformation(token, windows.TokenElevation, (*byte)(unsafe.Pointer(&elevated)), uint32(unsafe.Sizeof(elevated)), &n); err != nil {
		return err
	}
	if elevated != 0 {
		return errors.New("winjob: token is elevated")
	}
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return err
	}
	groups, err := token.GetTokenGroups()
	if err != nil {
		return err
	}
	for _, g := range groups.AllGroups() {
		if g.Sid.Equals(admins) {
			return errors.New("winjob: token has Administrators membership")
		}
	}
	return nil
}

func tokenUserSID(token windows.Token) (*windows.SID, error) {
	user, err := token.GetTokenUser()
	if err != nil {
		return nil, err
	}
	return user.User.Sid, nil
}
