// Package startcheck holds what the server's model assignment start check and the host command's
// upgrade share: the flag that makes the server print the keys its start check wants an entry for,
// and the words each refusal of that check begins with.
package startcheck

const (
	// KeysFlag, the server's only argument, prints the model assignment keys of the set it runs, one
	// product/role a line, and exits.
	KeysFlag = "--assignment-keys"
	// AssignmentRefusal begins every refusal of the server's model assignment start check; the
	// upgrade's health looks for it in the application's log.
	AssignmentRefusal = "server: model assignment"
)
