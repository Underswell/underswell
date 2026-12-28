package pkgsource

import "context"

// SourceLister is the store's read of the live sources.
type SourceLister interface {
	PackageSources(ctx context.Context) ([]Stored, error)
}

// CredentialReader reads a source's credential file: the preparation's reader, here the probe's.
type CredentialReader interface {
	Read(id string) (Credential, error)
}

// DirCredentials is the reader over the source-secrets directory (ReadCredential).
type DirCredentials struct{ Dir Dir }

// NewChecker is the checker over the source-secrets directory d: the store's live sources, the credential files read
// as DirCredentials, the source's lock taken as a writer takes it (Service.Held) and the runner p. The application
// builds ONE and shares it.
func NewChecker(store SourceLister, d Dir, p Prober) *Checker {
	return &Checker{Store: store, Creds: DirCredentials{Dir: d}, Hold: Service{Secrets: d}, Prober: p}
}

// Read gives the credential of the source id; a missing, linked or misformed file is an error, and so is a change
// that did not end (ErrFileBehind: Dir.Unfinished), which the file may not match.
func (d DirCredentials) Read(id string) (Credential, error) {
	if err := d.Dir.Unfinished(id); err != nil {
		return Credential{}, err
	}
	return ReadCredential(d.Dir, id)
}
