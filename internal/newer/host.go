package newer

import "strings"

const files = "https://github.com/Underswell/underswell/releases/latest/download/"

// installLine is the install line of the system where Underswell runs. The server's container sees
// its host's kernel and machine: WSL2's kernel names Microsoft, and the Linux of a Mac runs on
// Apple's virtualization. Anything else is Linux.
func installLine(read func(string) ([]byte, error)) string {
	says := func(path, word string) bool {
		raw, err := read(path)
		return err == nil && strings.Contains(strings.ToLower(string(raw)), word)
	}
	switch {
	case says("/proc/sys/kernel/osrelease", "microsoft"):
		return "irm " + files + "install-windows.ps1 | iex"
	case says("/sys/class/dmi/id/product_name", "apple virtualization"):
		return "curl -fsSL " + files + "install-mac.sh | sh"
	}
	return "curl -fsSL " + files + "install.sh | sh"
}
