package authcmd

import (
	"context"
	"os"
	"time"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// mintKind is what the mint subcommands differ in: the token's name in the messages, the token
// file's mode, the mint, and the revoke that undoes it when the file cannot be written.
type mintKind struct {
	name   string
	mode   os.FileMode
	mint   func(*auth.Service, context.Context, string, time.Duration) (auth.Issued, error)
	revoke func(*storage.AuthStore, context.Context, string) (bool, error)
}

// pmMint is uw-auth mint-pm-token.
var pmMint = mintKind{"pm", 0o600, (*auth.Service).MintPM, (*storage.AuthStore).RevokePMBearer}

// ownerMint is uw-auth mint-owner-token.
var ownerMint = mintKind{"owner", 0o400, (*auth.Service).MintOwner, (*storage.AuthStore).RevokeCLIBearer}

// agentMint is uw-auth mint-agent-token: a 0600 file.
var agentMint = mintKind{"agent", 0o600, (*auth.Service).MintAgent, (*storage.AuthStore).RevokeAgentBearer}
