package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/pkgsource"
)

// The package-source routes' ports and view (dynamic sandbox slice 2): the view has the definition and, of a
// credential, its kind and who set it when; never a value.

// SourceService is pkgsource.Service, the one apply the host's uw-auth shares.
type SourceService interface {
	List(ctx context.Context) ([]pkgsource.Stored, error)
	Add(ctx context.Context, s pkgsource.Source, by pkgsource.Actor) (pkgsource.Stored, error)
	Set(ctx context.Context, id string, revision int64, s pkgsource.Source, by pkgsource.Actor) (pkgsource.Stored, error)
	SetCredential(ctx context.Context, id string, revision int64, c pkgsource.Credential, by pkgsource.Actor) (pkgsource.Stored, error)
	Remove(ctx context.Context, id string, revision int64, by pkgsource.Actor) (pkgsource.Stored, error)
}

// Reentry is auth.Service.Reenter: the password typed again before a credential write.
type Reentry interface {
	Reenter(ctx context.Context, p auth.Principal, password []byte, source string) error
}

type sourcesHandler struct {
	*handler
	svc     SourceService
	reenter Reentry
}

// sourceView is a source as the routes show it: the definition and, of its credential, the kind, whether it is set,
// and who set it when.
func sourceView(s pkgsource.Stored) map[string]any {
	v := map[string]any{"id": s.ID, "name": s.Name, "kind": s.Kind, "url": s.URL, "mode": s.Mode, "patterns": texts(s.Patterns),
		"projects": texts(s.Projects), "ca": s.CA, "private_address": s.PrivateAddress, "ip_literal": s.IPLiteral,
		"enabled": s.Enabled, "credential": s.Credential, "credential_set": s.Credential != "none" && s.Credential != "",
		"revision": s.Revision, "created_at": s.CreatedAt, "changed_by": s.ChangedBy, "changed_via": s.ChangedVia}
	if !s.CredentialSetAt.IsZero() {
		v["set_at"], v["set_by"], v["set_via"] = s.CredentialSetAt, s.CredentialSetBy, orNull(s.CredentialSetVia)
	}
	return v
}

// texts is never nil, so a list shows as [].
func texts(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// decodeFields reads a strict JSON object (decode's checks) whose keys are among fields; each value is read into
// its field's pointer, and a key left out keeps the zero value.
func decodeFields(r *http.Request, fields map[string]any) error {
	var raw map[string]json.RawMessage
	if err := decode(r, &raw); err != nil {
		return err
	}
	for k, v := range raw {
		f, ok := fields[k]
		if !ok {
			return errors.New("unknown field " + k)
		}
		if err := json.Unmarshal(v, f); err != nil {
			return err
		}
	}
	return nil
}
