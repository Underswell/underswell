package toolchain

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"
)

// AngularRunner says how a project runs, from workspace, the content of file (its angular.json): ng true for "ng test".
// vitestConfig tells whether the folder has a Vitest configuration; installed gives a package's version, "" when none
// is read; files are the committed ones. An unsupported project is a *Refusal. Create and observer call it.
func AngularRunner(file string, workspace []byte, files []string, vitestConfig bool, installed func(name string) string, manifests map[string][]byte) (ng bool, err error) {
	refuse := func(why string) (bool, error) { return false, &Refusal{"the Angular test setup", file, 0, why} }
	targets, names, ok := angularTargets(workspace)
	switch {
	case !ok:
		return refuse("angular.json cannot be read as a workspace")
	case angularAmbiguous(workspace) != "":
		return refuse(angularAmbiguous(workspace))
	case len(targets) == 0:
		return false, nil
	case len(targets) > 1:
		return refuse("several projects have a test target: " + strings.Join(names, ", ") + "; only one tested project is supported")
	}
	builder, options := jsonText(targets[0]["builder"]), jsonObject(targets[0]["options"])
	configured, one := angularConfiguration(targets[0])
	if !one {
		return refuse("defaultConfiguration must name exactly one configuration that exists, with no comma and no space around it")
	}
	maps.Copy(options, configured)
	runner, browsers := options["runner"], []json.RawMessage(nil)
	browsersSet := options["browsers"] != nil && (json.Unmarshal(options["browsers"], &browsers) != nil || len(browsers) > 0)
	switch {
	case jsonText(runner) == "karma" || strings.HasSuffix(builder, ":karma"):
		return refuse(angularKarma)
	case browsersSet:
		return refuse(angularKarma)
	case builder == "@angular/build:unit-test":
		if runner != nil && jsonText(runner) != "vitest" {
			return refuse("the unit-test runner " + string(runner) + " is not supported: only vitest")
		}
		if name := angularNamedCLI(manifests); name != "" {
			return refuse(name + " takes the name @angular/cli, so ng would load the project in place of the installed CLI: rename the package")
		}
		if why := angularSpoiled(file, workspace, files, names[0], options); why != "" {
			return refuse(why)
		}
		return angularVersions(refuse, installed)
	case vitestConfig:
		return false, nil
	}
	return refuse("the test builder " + strconv.Quote(builder) + " is not supported and the folder has no Vitest configuration")
}
