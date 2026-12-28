package tdd

import (
	"encoding/json"

	"underswell/internal/product"
	"underswell/internal/sandbox"
)

// StartManifest is the TDD product's starting tree: the engine reads the Analyst's starting tree
// once, before its agent, and records it as the phase's one tdd-protected-tests entry of subject
// tdd/manifest/start, bound to the base commit. The protection gate compares the Analyst's
// candidate manifest with it.
func StartManifest() *product.StartTree {
	return &product.StartTree{Kind: KindProtectedTests, Subject: SubjectStartManifest, Encode: encodeStartManifest}
}

// FinalManifest is the TDD product's candidate manifest: the engine takes it from the candidate
// snapshot's existing stream and records it as each phase's one tdd-protected-tests entry of
// subject tdd/manifest/final, bound to the candidate's commit and content digest. The Analyst's is
// the protected manifest its successors are judged against.
func FinalManifest() *product.StartTree {
	return &product.StartTree{Kind: KindProtectedTests, Subject: SubjectManifest, Encode: encodeStartManifest}
}

// ManifestKind is the registration of the tdd-protected-tests kind: its strict decoder.
func ManifestKind() product.Kind {
	return product.Kind{Name: KindProtectedTests, Decode: func(raw json.RawMessage) error { _, err := DecodeManifest(raw); return err }}
}

// encodeStartManifest is the manifest of the tree as read: every file with its mode, content
// digest and symlink target, the commit and the content digest. The kind's own validation
// (Payload) refuses anything it cannot hold.
func encodeStartManifest(t sandbox.Tree) (json.RawMessage, error) {
	var entries []ManifestEntry // nil, refused, when the tree has no files list
	if t.Files != nil {
		entries = make([]ManifestEntry, 0, len(t.Files))
	}
	for _, f := range t.Files {
		entries = append(entries, ManifestEntry{Path: f.Path, Mode: f.Mode, ContentDigest: f.ContentDigest, SymlinkTarget: f.SymlinkTarget})
	}
	return ProtectedTests{Version: EvidenceVersion, Commit: t.Commit, SnapshotDigest: t.Digest, Entries: entries}.Payload()
}
