package wizard

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"underswell/internal/auth"
)

// The body limits of the two write routes.
const (
	accountBodyLimit      = 4096
	registrationBodyLimit = 8192
)

// Accounts is what the wizard asks of the auth service.
type Accounts interface {
	AccountsExist(context.Context) (bool, error)
	CreateFirstAccountWithoutTOTP(context.Context, string, []byte) (auth.Enrollment, error)
	Start(context.Context, string, []byte, string, string) (auth.Started, error)
}

type server struct {
	accounts Accounts
	state    *State
	log      *slog.Logger
}

// readStrings reads a JSON object holding exactly the named keys, each a string, and nothing after it.
func readStrings(r *http.Request, keys ...string) (map[string]string, bool) {
	d := json.NewDecoder(r.Body)
	var raw map[string]*string
	if err := d.Decode(&raw); err != nil || len(raw) != len(keys) {
		return nil, false
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, false
	}
	out := map[string]string{}
	for _, k := range keys {
		v := raw[k]
		if v == nil {
			return nil, false
		}
		out[k] = *v
	}
	return out, true
}

func refuse(w http.ResponseWriter, status int, code, text string) {
	writeJSON(w, status, map[string]string{"error": text, "code": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
