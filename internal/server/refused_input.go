package server

import (
	"fmt"
	"strings"

	"underswell/internal/api"
	"underswell/internal/engine"
)

// refusedInput is the API's refusal of a product input the engine refused (console v2 S1g): an api.RefusedInput whose
// detail is the engine's reason after its fixed prefix. Both refusals stay in the chain.
func refusedInput(err error) error {
	_, detail, _ := strings.Cut(err.Error(), engine.ErrBadInput.Error()+": ")
	return fmt.Errorf("server: %w: %w", &api.RefusedInput{Detail: detail}, err)
}
