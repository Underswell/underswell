package codexrun

import (
	"slices"
	"strings"

	"underswell/internal/models"
)

// The image's catalog holds our names only. A name the person added gets a file of one entry for its turn, made
// inside the identity container from the image's own entry of templateModel, so the server keeps no copy of it: the
// same stripped tool fields, with the asked name (M9; measured on the pinned CLI).
const (
	TurnCatalogPath = "/tmp/uw-codex-catalog.json"
	templateModel   = "gpt-6.2-sol"
)

// catalogFor is the catalog the vector of model names.
func catalogFor(model string) string {
	if slices.Contains(models.CodexProposed(), model) {
		return CatalogPath
	}
	return TurnCatalogPath
}

// TurnCatalogScript is the shell that writes the turn's catalog, "" for a name of the image's catalog. The image's
// file is written with one space a level, so an entry's braces stand at two and its names at three; no JSON string
// holds a line end. model has the checked form of a name: letters, digits, dot and dash.
func TurnCatalogScript(model string) string {
	if catalogFor(model) == CatalogPath {
		return ""
	}
	pick := `/^  \{$/ { entry = ""; on = 1 }
on { entry = entry $0 "\n" }
on && /^  \},?$/ {
  on = 0
  if (index(entry, "\n   \"slug\": \"` + templateModel + `\",\n")) {
    sub(/\},\n$/, "}\n", entry)
    printf "{\"models\":[\n%s]}\n", entry
    found = 1
  }
}
END { exit !found }`
	name := `s/^   "(slug|display_name)": "[^"]*"/   "\1": "` + model + `"/`
	return strings.Join([]string{
		"awk '" + pick + "' " + CatalogPath + " > " + TurnCatalogPath +
			` || { echo "uw: no catalog entry for the model" >&2; exit 125; }`,
		"sed -E -i '" + name + "' " + TurnCatalogPath, ""}, "\n")
}
