// Package textenv is the one definition of the character type every run of project code gets: the product tools,
// the dependency preparation and the UW Vessel steps.
package textenv

// Vars is that environment as name=value entries, in a fresh slice. It sets the character type only, so Java keeps its
// en_US formats and dates, numbers, messages and sort order stay C's; a command's own LC_ALL or LC_CTYPE still wins.
// PYTHONUTF8 keeps the UTF-8 mode Python takes by itself without a locale.
func Vars() []string {
	return []string{"LC_CTYPE=C.UTF-8", "PYTHONUTF8=1"}
}
