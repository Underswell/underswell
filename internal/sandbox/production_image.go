package sandbox

// ProductionImage is the sandbox image production runs as its --sandbox-image until DS-B2: an image of an earlier
// release, approved by name in the release's file of approved images. It is now no profile image: no profile's task is
// accepted on it; the Go and Angular rows of the e2e suite run it.
var ProductionImage = ProfileImage{
	ID:       "sha256:1dfe0cb9afd099a17ec5e2c5f53446d2b58c3d5534344af264f52f9a94101614",
	Approval: "2026-12-20-693",
}
