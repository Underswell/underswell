package pkgsource

import "context"

// set stores the definition. A credential is the owner's grant to one destination: the database clears it, and advances
// the revision, in the same statement as a definition that moves the destination, and a rejected change (a stale
// revision, a name that is taken) changes nothing, the credential and the revision included. The file of a source that
// has a credential is renewed for the revision of the change, or removed after the commit when the database cleared the
// credential (renew).
func (s Service) set(ctx context.Context, id string, revision int64, src Source, by Actor) (Stored, error) {
	all, err := s.Store.PackageSources(ctx)
	if err != nil {
		return Stored{}, err
	}
	for _, old := range all {
		if old.ID == id && old.Revision == revision && old.Credential != "none" && old.Credential != "" {
			return s.renew(ctx, id, revision, src, by)
		}
	}
	return s.Store.SetSource(ctx, id, revision, src, by)
}
