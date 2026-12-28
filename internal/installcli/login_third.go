package installcli

import "errors"

// thirdLeavesOut refuses the sign-in that would push OpenCode out: the application takes two providers, Codex and Claude
// first (withSessions), and it does not start, nor its console, while a role is on one that it no longer has.
func thirdLeavesOut(dir, name string, slot int) error {
	other := map[string]string{"codex": "claude", "claude": "codex"}[name]
	if other == "" || slot > 1 {
		return nil
	}
	if _, found, err := LoadSession(dir, name); found || err != nil { // it may be renewed
		return nil
	}
	for _, provider := range []string{other, "opencode"} {
		if s, _, _ := LoadSession(dir, provider); !s.Usable {
			return nil
		}
	}
	return errors.New(other + " and opencode are connected, and Underswell runs two providers at most: opencode would be left out." + newline +
		"To use " + name + " in its place: choose " + other + " for every role in the console (Operations, View assignments), remove the file " +
		sessionFile(dir, "opencode") + ", then run " + loginLine(name, slot) + " again")
}
