package installcli

import (
	_ "embed"
	"strings"
)

// prepareScript is the one shell line of the recipe, block 3 (the prepare container).
//
//go:embed prepare.sh
var prepareScript string

// canonicalConfig is the three-key config that git init --bare --template= writes (block 4).
var canonicalConfig = strings.Join([]string{"[core]", tab + "repositoryformatversion = 0", tab + "filemode = true",
	tab + "bare = true", ""}, newline)

const tab = string(rune(9))
