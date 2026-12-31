package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"underswell/internal/auth"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// MaxInstructionBytes caps an instruction: 4 KiB of UTF-8, checked after decoding. The create body
// is capped by the guard at authweb.TaskCreateBodyLimit (64 KiB), a transport limit only.
const MaxInstructionBytes = 4096

// commitID is a full lower-case commit id.
var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

type createRequest struct {
	Project     *string `json:"project"`
	BaseCommit  *string `json:"base_commit"`
	Instruction *string `json:"instruction"`
	// ProductInput is the product's task input, passed on as sent; absent or null is none. The product
	// decodes it strictly.
	ProductInput json.RawMessage `json:"product_input"`
}

// validate checks the body against the one project and the instruction rules.
func (h *handler) validate(body createRequest) (NewTask, string) {
	switch {
	case body.Project == nil || body.BaseCommit == nil || body.Instruction == nil:
		return NewTask{}, "body must be {project, base_commit, instruction}"
	case *body.Project != h.project.Name:
		return NewTask{}, "unknown project"
	case h.project.FromVolume && !commitID.MatchString(*body.BaseCommit):
		return NewTask{}, "base_commit must be a full lower-case commit id"
	case !h.project.FromVolume && *body.BaseCommit != h.project.BaseCommit:
		return NewTask{}, "base_commit is not the project's base commit"
	}
	in := *body.Instruction
	if problem := validInstruction(in); problem != "" {
		return NewTask{}, problem
	}
	return NewTask{Project: *body.Project, BaseCommit: *body.BaseCommit, Instruction: in, ProductInput: productInput(body.ProductInput)}, ""
}

// productInput is a create's product input as sent, or nil for none: absent, empty or null. The
// JSON route and the console both take it through here; the product decodes it strictly in the
// engine.
func productInput(sent []byte) []byte {
	if len(sent) == 0 || bytes.Equal(sent, []byte("null")) {
		return nil
	}
	return bytes.Clone(sent)
}

// createAndStart is the one way both create routes reach the starter. 64 KiB is a transport limit
// only: a product input over the core's 16 KiB cap that fits the body is refused here, as the
// product refuses a bad input, before anything is written.
func (h *handler) createAndStart(ctx context.Context, t NewTask) (Created, error) {
	if len(t.ProductInput) > storage.MaxProductInput {
		return Created{}, fmt.Errorf("api: %w", &RefusedInput{Detail: fmt.Sprintf("more than %d bytes", storage.MaxProductInput)})
	}
	return h.starter.CreateAndStart(ctx, t)
}

// validInstruction returns why an instruction is refused, or "".
func validInstruction(in string) string {
	switch {
	case strings.TrimSpace(in) == "":
		return "the instruction is empty"
	case len(in) > MaxInstructionBytes:
		return fmt.Sprintf("the instruction is longer than %d bytes", MaxInstructionBytes)
	case strings.ContainsRune(in, 0):
		return "the instruction contains a NUL character"
	case !utf8.ValidString(in):
		return "the instruction is not valid UTF-8"
	}
	return ""
}

func (h *handler) create(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	tell(w, did.Refused, "", "")
	var body createRequest
	if err := decode(r, &body); err != nil {
		refuseBody(w, err, "body must be {project, base_commit, instruction}")
		return
	}
	t, problem := h.validate(body)
	if problem != "" {
		refuse(w, http.StatusBadRequest, problem)
		return
	}
	t.CreatedBy = p.AccountID
	created, err := h.createAndStart(r.Context(), t)
	switch {
	case errors.Is(err, ErrLandBusy): // before a busy slot: it is one too (lanes B)
		conflict(w, "land-busy", ErrLandBusy.Error())
	case errors.Is(err, storage.ErrAttemptOpen):
		conflict(w, "attempt-open", "an attempt is already open")
	case errors.Is(err, ErrBadInput):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the product refuses the product_input", "field": "product_input",
			"detail": refusedDetail(err)}) // console v2 S1g
	case errors.Is(err, ErrStaleTarget):
		conflict(w, "stale-target", "base_commit is not the commit of the project's target ref")
	case errors.Is(err, ErrUnexpectedMetadata):
		conflict(w, "unexpected-metadata", "the project repository holds unexpected metadata; the engine log names it")
	case err != nil:
		tell(w, did.Unknown, "", "")
		h.internal(w, "create task", err)
	default:
		tell(w, did.Done, did.TaskThing, created.TaskID)
		writeJSON(w, http.StatusCreated, map[string]string{"task_id": created.TaskID, "attempt_id": created.AttemptID})
	}
}
