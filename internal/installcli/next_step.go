package installcli

import "context"

// accountFact is what is known of the first console account.
type accountFact int

const (
	accountUnknown accountFact = iota
	accountNone
	accountExists
)

// nextWay is the way on from the facts of an installation.
type nextWay int

const (
	stepUnread nextWay = iota // the account could not be read
	stepEnroll                // no account, and no page can create it
	stepPage                  // no account: the page of an installation with no project creates it
	stepUse                   // the account exists
)

// nextStep is the one rule of what comes next. A registered project's application only offers the sign-in, so with no
// account there, or with no console, the account is made in the terminal.
func nextStep(account accountFact, registered, console bool) nextWay {
	switch {
	case account == accountUnknown:
		return stepUnread
	case account == accountExists:
		return stepUse
	case registered || !console:
		return stepEnroll
	}
	return stepPage
}

// accountUnread is said instead of a next step that depends on an account that could not be read. enroll is the way on
// in both cases: it creates the account that is missing and leaves one that exists as it is.
const accountUnread = "whether the first account exists could not be read; next: underswell enroll, which changes nothing when it exists"

// accountOf reads the fact from a database that runs.
func accountOf(ctx context.Context, env Env) (accountFact, error) {
	n, err := countAccounts(ctx, env)
	switch {
	case err != nil:
		return accountUnknown, err
	case n == 0:
		return accountNone, nil
	}
	return accountExists, nil
}
