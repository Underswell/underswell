package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path"
	"slices"
	"strings"

	"underswell/internal/prep"
)

// recipeOf is the recipe that prepares plan's dependencies, with the Python list rendered at /tmp/uw/requirements.txt
// without the packages the project's owner excluded, and the requirements it dropped. Python with only a
// pyproject.toml has no list to install from: it is refused by name.
func recipeOf(pl DynPlan, excluded []string) (prep.Recipe, []string, error) {
	switch pl.Build.Tool {
	case "maven":
		var poms []string
		for _, f := range pl.Files {
			if path.Base(f.Path) == "pom.xml" {
				poms = append(poms, f.Path)
			}
		}
		return prep.Maven(poms), nil, nil
	case "gradle":
		return prep.Gradle(), nil, nil
	case "dotnet":
		locked := slices.ContainsFunc(pl.Files, func(f prep.File) bool { return strings.HasSuffix(f.Path, "packages.lock.json") })
		return prep.NuGet(pl.Build.File, locked), nil, nil
	case "unlocked":
		return prep.Recipe{}, nil, errors.New("engine: pyproject.toml alone names no list of wheels to install: add a lock file (uv.lock, poetry.lock, pdm.lock, Pipfile.lock) or a requirements.txt")
	case "npm", "pnpm", "yarn", "yarn-berry":
		r, err := nodeRecipe(pl)
		return r, nil, err
	case "cargo":
		if err := rustSources(pl.Data); err != nil {
			return prep.Recipe{}, nil, err
		}
		return prep.Cargo(pl.Stubs), nil, nil
	case "gomod":
		if err := goNames(pl.Files, pl.Data); err != nil {
			return prep.Recipe{}, nil, err
		}
		if err := goSources(pl.Data); err != nil {
			return prep.Recipe{}, nil, err
		}
		return prep.GoMod(), nil, nil
	case "uv", "poetry", "pdm", "pipenv", "requirements":
	default:
		return prep.Recipe{}, nil, errors.New("engine: no recipe for the build tool " + pl.Build.Tool + " of the ecosystem " + pl.Ecosystem)
	}
	list, hashed := string(pl.Data[pl.Build.File]), pl.Build.Tool != "requirements"
	note := ""
	if hashed {
		var err error
		if list, note, err = prep.PyLockAt(pl.Build.File, pl.Data[pl.Build.File], pl.Base.Version); err != nil {
			return prep.Recipe{}, nil, err
		}
	}
	kept, dropped, err := prep.Requirements(list, excluded)
	if err != nil {
		return prep.Recipe{}, nil, err
	}
	if prep.ExcludesPytest(excluded) {
		return prep.Recipe{}, nil, errors.New(prep.PytestRefusal)
	}
	kept, added, err := prep.WithPytestSet(kept, hashed, pl.Base.Version, excluded)
	if err != nil {
		return prep.Recipe{}, nil, err
	}
	r := prep.Pip(hashed)
	if note != "" {
		r.Notes = []string{note}
	}
	if len(added) > 0 {
		r.Notes = append(r.Notes, prep.PytestNotice(added))
	}
	r.Files = append(r.Files, prep.BundleFile{Path: "/tmp/uw/requirements.txt", Content: kept})
	return r, dropped, nil
}

// exclusionRevision is the key's source revision for a set of excluded packages: empty for none, else a digest of the
// sorted names, so that excluding a package prepares again (the key covers everything the prepared set depends on).
func exclusionRevision(excluded []string) string {
	if len(excluded) == 0 {
		return ""
	}
	names := slices.Clone(excluded)
	slices.Sort(names)
	sum := sha256.Sum256([]byte(strings.Join(names, string(rune(10)))))
	return "excluded-" + hex.EncodeToString(sum[:6])
}
