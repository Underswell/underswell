package sandbox

// helperImage is the image of an attempt's helper containers, prepare and populate: Spec.HelperImage, beside Image,
// which names the core image once the sandbox itself runs a composed image. Empty, as NewSpec leaves it, the
// helpers run Image, as before.
func (s Spec) helperImage() string {
	if s.HelperImage != "" {
		return s.HelperImage
	}
	return s.Image
}
