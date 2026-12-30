package installcli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// openCodeHint tells what the opencode sign-in asks: its key is pasted at the CLI's own prompt.
const openCodeHint = "login: the opencode sign-in follows, in a container that reaches only opencode.ai. " +
	"Choose OpenCode in its list and paste your OpenCode key at its own prompt; nothing you type passes through this command."

// The two nonfatal startup warnings of the pinned codex 0.174.0 (codex-rs/arg0/src/lib.rs, rust-v0.174.0): each is one line that
// starts with these words and ends with the system error; codex goes on after it.
const (
	warnAlias = "WARNING: proceeding, even though we could not create PATH aliases: "
	warnClean = "WARNING: failed to clean up stale arg0 temp dirs: "
)

// statusScript runs the vendor's status command in the identity container and prints its own answer, so that what docker does
// before the command ran (exit 1, 125 to 127, a killed client) never reads as one: $1 is the text the vendor prints when no login
// exists (empty when its exit 1 says it), the rest is the vendor's command. The vendor's lines are compared and never printed:
// UW-NONE only when exactly one line is that text and every other line is one of the two warnings (any other line, such as a
// login it could not load, or a second answer line, gives none).
const statusScript = "n=$1; shift; o=$(" + double + "$@" + double + " 2>&1); r=$?; echo UW-STATUS:$r; k=0; u=0; [ -n " + double + "$n" + double +
	" ] && { printf %s " + double + "$o" + double + "; echo; } | { while IFS= read -r l; do case " + double + "$l" + double + " in " + double + "$n" +
	double + ") k=$((k+1));; " + double + warnAlias + double + "*|" + double + warnClean + double + "*) ;; *) u=$((u+1));; esac; done;" +
	" [ $k -eq 1 ] && [ $u -eq 0 ] && echo UW-NONE; }; exit 0"

// statusCommand is the vendor's status command wrapped by statusScript.
func (p provider) statusCommand() []string {
	return append([]string{"sh", "-c", statusScript, "uw-status", p.NoLogin}, p.Status...)
}

// statusAnswer reads statusScript's output: usable for exit 0, not usable for exit 1 (with UW-NONE when the vendor has a NoLogin
// text); anything else is no answer.
func (p provider) statusAnswer(out string) (usable, ok bool) {
	lines := strings.Split(strings.TrimSuffix(out, newline), newline)
	switch {
	case len(lines) == 1 && lines[0] == "UW-STATUS:0":
		return true, true
	case len(lines) == 1 && lines[0] == "UW-STATUS:1" && p.NoLogin == "":
		return false, true
	case len(lines) == 2 && lines[0] == "UW-STATUS:1" && lines[1] == "UW-NONE" && p.NoLogin != "":
		return false, true
	}
	return false, false
}

// statusCheck answers whether the session is usable. It is an answer only when the status script ran and printed its own
// sentinel line (statusAnswer); docker failing before the command ran (exit 1 for a daemon that does not answer or an attachment
// that fails, 125, 126, 127, a killed client), an output with no sentinel, a vendor that failed to load its login and a check
// interrupted before or after its command ran are no answer: an error, so no sign-in starts and no record is replaced.
func statusCheck(ctx context.Context, env Env, p provider, image string) (bool, error) {
	res, err := env.Runner.Run(ctx, p.run(image, false, p.statusCommand()))
	if err != nil {
		return false, err
	}
	if ctx.Err() != nil {
		return false, errors.New("the " + p.Name + " status check was interrupted: it gave no answer and nothing was recorded")
	}
	if res.Exit != 0 {
		return false, fmt.Errorf("the %s status check could not run: docker exited %d: %s", p.Name, res.Exit, lastLine(res.Stderr))
	}
	usable, ok := p.statusAnswer(res.Stdout)
	if !ok {
		return false, errors.New("the " + p.Name + " status check gave no answer about the session: it did not report whether a login exists, and nothing was recorded")
	}
	return usable, nil
}

// signIn opens the proxy, asks the vendor's status, and only when no usable session is there
// hands the terminal to the vendor's sign-in and asks the status again. It answers whether
// the session is usable. The proxy and the network are removed at the end.
func signIn(ctx context.Context, std IO, env Env, p provider, image, proxy string) (bool, error) {
	done, err := openProxy(ctx, std, env, proxy)
	defer done()
	if err != nil {
		return false, err
	}
	check := func() (bool, error) { return statusCheck(ctx, env, p, image) }
	usable, err := check()
	if err != nil || usable {
		if usable {
			fmt.Fprintln(std.Stdout, "login:", p.Name, "is already signed in; nothing was typed")
		}
		return usable, err
	}
	if p.Name == "opencode" {
		fmt.Fprintln(std.Stdout, openCodeHint)
	} else {
		fmt.Fprintln(std.Stdout, "login: the", p.Name, "sign-in follows, in a container that reaches only the vendor.",
			"Open the address it prints in your own browser. Nothing you type passes through this command.")
	}
	code, err := env.Attach(ctx, p.run(image, true, p.Login))
	if err != nil {
		return false, fmt.Errorf("docker could not be run: %w", err)
	}
	if ctx.Err() != nil {
		return false, errors.New("the sign-in was interrupted: no check ran and nothing was recorded; run underswell login " + p.Name + " again")
	}
	if code != 0 {
		fmt.Fprintln(std.Stdout, "login: the sign-in ended with exit", code)
	}
	return check()
}

// restartWith starts the application again with the connected runtimes when a project is
// registered, and the console's page when none is: a composition that did not change restarts nothing.
func restartWith(ctx context.Context, std IO, env Env) error {
	if _, registered, err := LoadRegistration(env.StateDir); err != nil {
		return err
	} else if !registered {
		if refreshPage(ctx, std, env) {
			loginNext(ctx, std, env, false)
		}
		return nil
	}
	unlock, err := holdSwitch(env)
	if err != nil {
		return err
	}
	defer unlock()
	project, _, err := LoadRegistration(env.StateDir) // under the lock
	if err != nil {
		return err
	}
	if env.Images, err = withSessions(env.Images, env.StateDir); err != nil {
		return err
	}
	if err := startDatabase(ctx, env); err != nil {
		return err
	}
	if err := startApp(ctx, std, env, project); err != nil {
		return err
	}
	loginNext(ctx, std, env, true)
	return nil
}

// loginNext is a login's last line: the one thing to do next. With no project and no account the page in the browser
// creates it.
func loginNext(ctx context.Context, std IO, env Env, registered bool) {
	account, _ := accountOf(ctx, env)
	back := ""
	if env.Images.Console != "" {
		back = "go back to the browser: " + env.Images.consoleURL()
	}
	switch nextStep(account, registered, back != "") {
	case stepUnread:
		fmt.Fprintln(std.Stdout, accountUnread)
	case stepEnroll:
		next := "next: underswell enroll"
		if back != "" {
			next += ", then " + back
		}
		fmt.Fprintln(std.Stdout, next)
	default:
		if back != "" {
			fmt.Fprintln(std.Stdout, back)
		}
	}
}
