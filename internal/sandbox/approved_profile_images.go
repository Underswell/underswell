package sandbox

// ProfileImage is one profile image the owner approved by name: its Id and the owner file. A task whose product
// names a profile is created only on a server started with that image.
type ProfileImage struct{ ID, Approval string }

// Ref is the image by its digest and no tag, as ApprovedSandboxImage.
func (p ProfileImage) Ref() string { return "uw-sandbox@" + p.ID }

// approvedProfileImages holds each profile image the owner approved by name; the comment above an entry names the
// commit its image was built from and the owner file. Empty now: a profile's task runs in the dynamic sandbox, and a
// server with no dynamic sandbox refuses it at create.
var approvedProfileImages = map[string]ProfileImage{}

// ApprovedProfileImage is the approved image of profile by its digest, and whether there is one.
func ApprovedProfileImage(profile string) (string, bool) {
	p, ok := approvedProfileImages[profile]
	if !ok {
		return "", false
	}
	return p.Ref(), true
}

// ApprovedProfileImages is a copy of the set, profile name to image.
func ApprovedProfileImages() map[string]ProfileImage {
	out := make(map[string]ProfileImage, len(approvedProfileImages))
	for k, v := range approvedProfileImages {
		out[k] = v
	}
	return out
}
