package authstate

import "time"

// Member is a person who is not removed. LastSeen is zero for one who never used the console in a browser.
type Member struct {
	ID, Username, Email string
	Confirmed, First    bool
	Since, LastSeen     time.Time
}

// OwnProfile is a person as she sees herself: with the address that waits to be confirmed and how its mail stands.
type OwnProfile struct {
	Member
	Pending, PendingMail string
}

// Invitation is an invitation nobody used, cancelled or replaced; it may be past its life.
type Invitation struct {
	ID, Username, Email string
	Expires             time.Time
	Mail                string // how its mail stands; empty when none was asked
}
