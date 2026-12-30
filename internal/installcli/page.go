package installcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

// startPage starts the console's page of an installation with no project (design first start, 2026-12-29): the
// application with --wizard and --wizard-start, told the connected providers and the setup code's hash and expiry
// ("" for none), and waits until it answers. A running one
// that did not change is left as it is. It replaces only an application of its own kind. It answers whether the page
// says that an account exists.
func startPage(ctx context.Context, env Env, hash string, expires time.Time) (exists bool, err error) {
	if err := checkSchema(ctx, env); err != nil {
		return false, err
	}
	if err := refuseForeignApp(ctx, env); err != nil {
		return false, err
	}
	text, err := composePage(env.Images, hash, expires)
	if err != nil {
		return false, err
	}
	if _, err := must(ctx, env.Runner, "start the console's page", composeCmd(text, "up", "-d", "app")); err != nil {
		return false, err
	}
	account, err := modeReady(ctx, IO{Stdout: io.Discard}, env, "start")
	if errors.Is(err, errReported) {
		return false, errors.New("interrupted")
	}
	if errors.Is(err, errWizardSilent) {
		return false, errors.New(pageSilent)
	}
	return account == "exists", err
}

// refuseForeignApp refuses when the daemon has an application that is not the one with no project. It runs before
// anything changes the composition: docker compose may remove a service that the composition does not name.
func refuseForeignApp(ctx context.Context, env Env) error {
	res, err := must(ctx, env.Runner, "look for the application",
		docker("ps", "--all", "--filter", "name=^"+appContainer+"$", "--format", "{{.Names}}"))
	if err != nil {
		return err
	}
	switch strings.TrimSpace(res.Stdout) {
	case "":
		return nil
	case appContainer:
		if !wizardRuns(ctx, env) {
			return errors.New(unrecorded(env))
		}
		return nil
	}
	return errors.New("the daemon's answer about the application is not understood")
}

// unfinishedUpgrade refuses the page while an upgrade of an installation with no project still owes its read-back:
// a sign-in would write rows, and the read-back would never be right again.
func unfinishedUpgrade(env Env) error {
	return owedUpgrade(env, "the console's page is not started")
}

// owedUpgrade refuses, with what is not done, while an upgrade of an installation with no project still owes its
// read-back: what writes rows would make it wrong for good.
func owedUpgrade(env Env, held string) error {
	path := filepath.Join(env.StateDir, projectlessCheck)
	if !hasEntry(path) {
		return nil
	}
	// The version of the upgrade that owes it, not of this command: a cut upgrade leaves the former command in place.
	next, kept := "run the same underswell upgrade command again", map[string]string{}
	if _, err := loadStrict(path, projectlessCheck, &kept); err == nil && kept["target"] != "" {
		next = "underswell upgrade " + kept["target"]
	}
	return errors.New("an upgrade is not finished, so " + held + "; next: " + next)
}

// pageSilent is the wait's end for the page: the wizard's words would name the wrong command.
const pageSilent = "it did not answer in 60 seconds; underswell status shows its container"

// nextSteps are what finishes an installation, as status names them: the first one gives the address of the page that
// creates the account.
var nextSteps = []string{
	"  underswell up",
	"  underswell login claude    # or codex, or opencode: one is enough",
	"  underswell project add --open NAME FOLDER",
}

// pageFailed is the one line of a page that did not start: the installation is good without it.
func pageFailed(std IO, err error) {
	fmt.Fprintln(std.Stdout, "warn page: the console's page did not start: "+strings.Join(strings.Fields(err.Error()), " "))
}

// openedPage is what up says of the page: the new setup code, or until when the one that was kept is valid.
type openedPage struct {
	account accountFact
	code    string
	kept    time.Time
}

// openPage starts the page for up: while there is no account it has a new setup code, which is returned. An upgrade
// keeps the one that is still valid, so the address that was printed stays good.
func openPage(ctx context.Context, env Env) (page openedPage, err error) {
	if page.account, err = accountOf(ctx, env); err != nil {
		return page, err
	}
	hash, expires := "", time.Time{}
	if page.account == accountNone && env.upgrading {
		if hash, expires, err = keptCode(ctx, env); err != nil {
			return page, err
		}
		if hash != "" && expires.After(env.Now()) {
			page.kept = expires
		}
	}
	if page.account == accountNone && page.kept.IsZero() {
		if page.code, hash, expires, err = newPageCode(env); err != nil {
			return page, err
		}
	}
	exists, err := startPage(ctx, env, hash, expires)
	if exists { // made meanwhile, in the terminal or with the former key: there is no key to give
		page.account, page.code, page.kept = accountExists, "", time.Time{}
	}
	return page, err
}

// upPage is up's end with no project and a recorded console: its last lines are the address to open, alone on its line.
// The setup code is printed there and nowhere else, in the address's fragment, which a browser never sends.
func upPage(ctx context.Context, std IO, env Env) error {
	page, err := openPage(ctx, env)
	if err != nil && ctx.Err() != nil {
		return errors.New("interrupted while the console's page was started; underswell status shows it")
	}
	if err != nil {
		pageFailed(std, err)
		var other otherSchema
		if errors.As(err, &other) {
			return nil
		}
		pageNext(std, page.account)
		return nil
	}
	fmt.Fprintln(std.Stdout, "from another machine:", tunnel(env), "then open the same address there")
	if !page.kept.IsZero() {
		fmt.Fprintln(std.Stdout, "the address that underswell up printed still creates your account, until "+page.kept.UTC().Format(time.RFC3339))
		return nil
	}
	if page.code == "" {
		fmt.Fprintln(std.Stdout, "open this address in your browser:")
		fmt.Fprintln(std.Stdout, env.Images.consoleURL())
		return nil
	}
	fmt.Fprintln(std.Stdout, "open this address in your browser and choose your password (it works once, for one hour):")
	fmt.Fprintln(std.Stdout, env.Images.consoleURL()+"#code="+page.code)
	return nil
}

// pageNext is up's end when the page did not start: the steps of the terminal.
func pageNext(std IO, account accountFact) {
	steps := nextSteps[1:]
	switch nextStep(account, false, false) {
	case stepUnread:
		fmt.Fprintln(std.Stdout, accountUnread)
		return
	case stepEnroll:
		steps = append([]string{"  underswell enroll"}, steps...)
	}
	fmt.Fprintln(std.Stdout, "next, in a terminal on this machine:")
	for _, step := range steps {
		fmt.Fprintln(std.Stdout, step)
	}
}

// refreshPage starts the page again after a login, so that it names the providers that are connected now; the setup
// code it was given is kept. A login is done whatever happens here: it only says what did not happen, and it answers
// whether the page was started.
func refreshPage(ctx context.Context, std IO, env Env) (started bool) {
	if env.Images.Console == "" {
		return false
	}
	err := func() error {
		unlock, err := holdSwitch(env)
		if err != nil {
			return err
		}
		defer unlock()
		// The setup wizard owns the application while it runs.
		wizard, err := holdWizardLock(env.StateDir, false)
		if err != nil {
			return err
		}
		defer wizard()
		if _, registered, err := LoadRegistration(env.StateDir); err != nil || registered {
			return err
		}
		if err := unfinishedUpgrade(env); err != nil {
			return err
		}
		if env.Images, err = withSessions(env.Images, env.StateDir); err != nil {
			return err
		}
		if err := refuseForeignApp(ctx, env); err != nil {
			return err
		}
		if err := startDatabase(ctx, env); err != nil {
			return err
		}
		hash, expires, err := keptCode(ctx, env)
		if err != nil {
			return err
		}
		if _, err := startPage(ctx, env, hash, expires); err != nil {
			return err
		}
		started = true
		return nil
	}()
	var held lockHeld
	switch {
	case errors.As(err, &held):
		fmt.Fprintln(std.Stdout, "warn page: the console's page still shows the former state: "+held.Error()+"; next: underswell up")
	case err != nil:
		pageFailed(std, err)
	}
	return started
}
