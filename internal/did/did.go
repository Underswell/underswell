// Package did is the closed words of "who did what" (users design v3, sections 4B and 6): the acts, the results and
// what a result is about. A leaf: the part that did the work says its result with these, and the guard of the route
// hands it to the store. Migration 035 holds the same lists in the database.
package did

// Act is an act of the closed list. The database keeps the code; the page has the sentence of each in its language.
type Act string

const (
	ListBegins          Act = "list_begins" // the list's first line, written by the migration
	SignedIn            Act = "signed_in"
	SignedOut           Act = "signed_out"
	FirstAccountMade    Act = "first_account_made"
	ProjectRegistered   Act = "project_registered"
	Invited             Act = "invited"
	InvitationReplaced  Act = "invitation_replaced"
	InvitationCancelled Act = "invitation_cancelled"
	EnteredByInvitation Act = "entered_by_invitation"
	Removed             Act = "removed"
	PasswordChanged     Act = "password_changed"
	PasswordByLink      Act = "password_by_link"
	LinkMade            Act = "link_made"
	ForgotPassword      Act = "forgot_password"
	AddressAsked        Act = "address_asked"
	AddressConfirmed    Act = "address_confirmed"
	TOTPOn              Act = "totp_on"
	TOTPOff             Act = "totp_off"
	TokenMade           Act = "token_made"
	TokenRevoked        Act = "token_revoked"
	Asked               Act = "asked"
	Decided             Act = "decided" // a route that can approve, reject or land; the result says which
	Approved            Act = "approved"
	Rejected            Act = "rejected"
	Landed              Act = "landed"
	Exported            Act = "exported"
	RanAgain            Act = "ran_again"
	Rebuilt             Act = "rebuilt"
	SaidToProject       Act = "said_to_project"
	ProjectStopped      Act = "project_stopped"
	MachineLookedFor    Act = "machine_looked_for"
	MachineAdded        Act = "machine_added"
	MachineChecked      Act = "machine_checked"
	MachineRemoved      Act = "machine_removed"
	MachineAccepted     Act = "machine_accepted"
	PlannerSwitchSet    Act = "planner_switch_set"
	ModelsSet           Act = "models_set"
	SandboxLimitsSet    Act = "sandbox_limits_set"
	ExclusionsSet       Act = "exclusions_set"
	ImageTrustSet       Act = "image_trust_set"
	SourceAdded         Act = "source_added"
	SourceChanged       Act = "source_changed"
	SourceRemoved       Act = "source_removed"
	SourceSecretSet     Act = "source_secret_set"
	SourceChecked       Act = "source_checked"
	BosunWritten        Act = "bosun_written"
	VesselJobMade       Act = "vessel_job_made"
	VesselJobCancelled  Act = "vessel_job_cancelled"
	VesselJobAbandoned  Act = "vessel_job_abandoned"
	RunnerRegistered    Act = "runner_registered"
	RunnerRetired       Act = "runner_retired"
	RunnerTokenMade     Act = "runner_token_made"
	RunnerTokenRevoked  Act = "runner_token_revoked"
	MailSet             Act = "mail_set"
	MailRemoved         Act = "mail_removed"
	MailTestSent        Act = "mail_test_sent"
	MailPairMade        Act = "mail_pair_made"
	MailPairReplaced    Act = "mail_pair_replaced"
	MailPairDropped     Act = "mail_pair_dropped"
	ModelAdded          Act = "model_added"
	ModelRenamed        Act = "model_renamed"
	ModelRemoved        Act = "model_removed"
	ModelAsked          Act = "model_asked"    // a proof of a name was asked for
	ModelUnproven       Act = "model_unproven" // it was asked and did not answer as needed
)

// Acts is the closed list, whole.
func Acts() []Act {
	return []Act{ListBegins, SignedIn, SignedOut, FirstAccountMade, ProjectRegistered, Invited, InvitationReplaced,
		InvitationCancelled, EnteredByInvitation, Removed, PasswordChanged, PasswordByLink, LinkMade, ForgotPassword,
		AddressAsked, AddressConfirmed, TOTPOn, TOTPOff, TokenMade, TokenRevoked, Asked, Decided, Approved, Rejected, Landed,
		Exported, RanAgain, Rebuilt, SaidToProject, ProjectStopped, MachineLookedFor, MachineAdded, MachineChecked,
		MachineRemoved, MachineAccepted, PlannerSwitchSet, ModelsSet, SandboxLimitsSet, ExclusionsSet, ImageTrustSet,
		SourceAdded, SourceChanged, SourceRemoved, SourceSecretSet, SourceChecked, BosunWritten, VesselJobMade,
		VesselJobCancelled, VesselJobAbandoned, RunnerRegistered, RunnerRetired, RunnerTokenMade, RunnerTokenRevoked,
		MailSet, MailRemoved, MailTestSent, MailPairMade, MailPairReplaced, MailPairDropped,
		ModelAdded, ModelRenamed, ModelRemoved, ModelAsked, ModelUnproven}
}

// Outcome is how a piece of work ended, said by the part that did it. Nothing said reads Unknown.
type Outcome string

const (
	Done     Outcome = "done"
	Already  Outcome = "already"  // it was so before; who did it first stays the author
	Accepted Outcome = "accepted" // will be done later
	Refused  Outcome = "refused"  // nothing was changed
	Unknown  Outcome = "unknown"
)

// The steps a result is of.
const (
	Work = "work"
	Mail = "mail"
)

// The kinds of thing a result is about.
const (
	TaskThing     = "task"
	DecisionThing = "decision"
	ProjectThing  = "project"
	SettingThing  = "setting"
	SourceThing   = "source"
	MachineThing  = "machine"
	JobThing      = "job"
	RunnerThing   = "runner"
	TokenThing    = "token"
	ImageThing    = "image"
	InviteThing   = "invitation" // Name is the invited user name: she has no account yet
)

// Thing is what an act was done to, by its own name: never a body, a key or a secret. A task's title and a
// decision's reason are not copied here; the reading takes them from their rows.
type Thing struct{ Kind, ID, Name string }

// Result is what the part that did the work says.
type Result struct {
	Did       Act     // the precise act when the route has several, else empty
	Outcome   Outcome // one of the five
	SubjectID string  // the account it was done to, or empty
	Thing     Thing
	About     string // a short word of ours: a-z, digits and _, at most 64
}
