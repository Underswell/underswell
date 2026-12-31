package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
	"underswell/internal/authweb"
	"unicode/utf8"
)

// Console v2 slice 1: read_routes.schema.json declares the top-level keys of every GET route. (checked)
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func refuse(w http.ResponseWriter, status int, reason string) {
	writeJSON(w, status, map[string]string{"error": reason})
}

// internal logs the error and answers with a fixed text: no detail reaches the caller.
func (h *handler) internal(w http.ResponseWriter, what string, err error) {
	h.log.Error("api internal error", "what", what, "error", err.Error())
	authweb.Lost(w)
	refuse(w, http.StatusInternalServerError, "internal error")
}

// refuseBody answers a body its handler refuses: 413 naming the route's limit when decode stopped
// at it (the guard's http.MaxBytesReader), otherwise 400 with the handler's own reason. A body that
// is only too large is never called invalid.
func refuseBody(w http.ResponseWriter, err error, reason string) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		refuse(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("request body exceeds %d bytes", tooLarge.Limit))
		return
	}
	refuse(w, http.StatusBadRequest, reason)
}

// decode reads a strict JSON body: invalid UTF-8 (which encoding/json would silently replace),
// unknown fields and trailing data are refused (as in C5). A body over the route's limit is the
// guard's *http.MaxBytesError, which refuseBody answers with 413.
func decode(r *http.Request, v any) error {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if !utf8.Valid(raw) {
		return errors.New("body is not valid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}

// uuid is the form the database gives every id.
var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
