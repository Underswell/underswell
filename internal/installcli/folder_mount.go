package installcli

import (
	"errors"
	"strings"
)

// unmountable are the characters a folder's path must not hold: the composition and the
// delivery container name the folder in a mount, where a comma or a double quote ends the
// value, a backslash escapes and a dollar sign is read as a variable.
var unmountable = "," + string(rune(34)) + string(rune(92)) + "$"

// mountable refuses a folder whose path a mount cannot carry as it is.
func mountable(folder string) error {
	bad := strings.ContainsAny(folder, unmountable)
	for _, c := range folder {
		bad = bad || c < 32 || c == 127
	}
	if bad {
		return typedRefusal("folder_unmountable", errors.New("the folder's path holds a comma, a double quote, a backslash, a dollar sign or a control character, which a mount cannot carry"))
	}
	return nil
}
