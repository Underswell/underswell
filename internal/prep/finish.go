package prep

import "slices"

// Finish lays a cache out after its recipe succeeded, in the preparation's container: under out it removes every path
// the recipe does not keep (Keeps; a link or any other kind of file is never kept), lays the NuGet global packages
// flat into nuget-feed when the recipe keeps a feed (Feed), and makes everything readable by every user, as chmod -R
// a+rX does: the sandbox and the verifier read the cache as other users.
func Finish(out string, keep, drop []string) error {
	root, err := openTree(out, ".", false)
	if err != nil {
		return err
	}
	defer root.Close()
	kept, err := prune(root, "", Recipe{Keep: keep, Drop: drop})
	if err == nil && slices.Contains(keep, "nuget-feed") {
		err = layFeedTree(root, kept)
	}
	if err != nil {
		return err
	}
	if err := root.Fix(".", readable); err != nil {
		return err
	}
	return makeReadable(root)
}
