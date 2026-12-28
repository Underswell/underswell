package tdd

import (
	"path"
	"slices"
	"strings"
)

// typecheckSource reports whether a line of --listFiles names a source file of the project: not a declaration file and
// not under node_modules. A declaration file is what TypeScript calls one: .d.ts, .d.mts, .d.cts and name.d.<any>.ts.
// An indented line says why a file was read (explainFiles).
func typecheckSource(line string) bool {
	ext := path.Ext(line)
	declaration := ext == ".ts" && strings.Contains(path.Base(line), ".d.") ||
		(ext == ".mts" || ext == ".cts") && strings.HasSuffix(line, ".d"+ext)
	return slices.Contains([]string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}, ext) && !declaration &&
		!strings.HasPrefix(line, " ") && !strings.Contains("/"+line, "/node_modules/")
}
