package api

import (
	"regexp"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// Console v2 S3a: the authority of a decision. The decision keeps the route of the principal that wrote it (never
// a credential) and the database its role (migration 018).

// okReference is the delegation the lander writes into the reason of a decision it makes: "OK sha256:<hex>", the
// digest of the OK file it acts on.
var okReference = regexp.MustCompile(`(?:^|\s)OK (sha256:[0-9a-f]{64})(?:\s|$)`)

// authorityOf is the route a decision written by p records: its via, and a bearer's kind.
func authorityOf(p auth.Principal) (via, kind string) {
	if p.Via == auth.ViaBearer {
		return p.Via, p.Kind
	}
	return p.Via, ""
}

// authorityJSON is a stored decision's authority. route is owner-console (a browser session), owner-token (a
// bearer), policy (Bosun's policy, never a person), delegated-ok (a bearer whose reason carries an OK reference) or not-recorded (a decision before 018).
func authorityJSON(d storage.StoredDecision) map[string]any {
	out := map[string]any{"recorded": d.Via != "", "account_id": d.AccountID, "role": orNull(d.Role), "via": orNull(d.Via),
		"token_kind": orNull(d.TokenKind), "route": "not-recorded", "ok": nil}
	switch d.Via {
	case storage.ViaPolicy:
		out["route"] = "policy"
	case auth.ViaSession:
		out["route"] = "owner-console"
	case auth.ViaBearer:
		out["route"] = "owner-token"
		if m := okReference.FindStringSubmatch(d.Reason); m != nil {
			out["route"], out["ok"] = "delegated-ok", m[1]
		}
	}
	return out
}

// orNull is s, or JSON null for "" (not recorded).
func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}
