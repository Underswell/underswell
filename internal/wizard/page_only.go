package wizard

import "net/http"

// noInstaller is the code of a write refused because no installer waits for the page.
const noInstaller = "no_installer"

// The sentences of that refusal; each names the command that does the step in a terminal. The account is refused only
// on a page that was given no setup code: with one, the page creates it.
const (
	noInstallerAccount = "run underswell up in a terminal: it prints the address"
	noInstallerProject = "no installer is waiting for this page: add the project with underswell project add --open NAME FOLDER " +
		"in a terminal on this machine"
)

// PageOnly makes the state that of the console's page, before the server serves.
func (s *State) PageOnly() { s.pageOnly = true }

// mode is the mode GET /wizard/state says.
func (s *State) mode() string {
	if s.pageOnly {
		return "start"
	}
	return "wizard"
}

// refusePageOnly answers 409 on the console's page and says whether it did.
func (s *server) refusePageOnly(w http.ResponseWriter, text string) bool {
	if s.state.pageOnly {
		refuse(w, http.StatusConflict, noInstaller, text)
	}
	return s.state.pageOnly
}
