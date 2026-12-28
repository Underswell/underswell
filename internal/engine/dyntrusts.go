package engine

import (
	"context"

	"underswell/internal/imagetrust"
)

// Trusts gives the live image trust settings of the installation (imagetrust.Service's List). A nil Trusts is no
// setting at all: only the publisher policy's images are allowed.
type Trusts interface {
	List(ctx context.Context) ([]imagetrust.Setting, error)
}
