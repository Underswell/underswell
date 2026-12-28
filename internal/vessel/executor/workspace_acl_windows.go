package executor

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// workspaceDescriptor builds the protected workspace DACL from canonical SIDs. The job ACE is
// read, write, execute, create and delete (0x1301ff).
func workspaceDescriptor(serviceSID, jobSID string) (*windows.SECURITY_DESCRIPTOR, error) {
	var ids [2]string
	for i, s := range []string{serviceSID, jobSID} {
		sid, err := windows.StringToSid(s)
		if err != nil {
			return nil, err
		}
		ids[i] = sid.String()
	}
	return windows.SecurityDescriptorFromString(fmt.Sprintf(
		"D:P(A;OICI;FA;;;%s)(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1301ff;;;%s)", ids[0], ids[1]))
}
