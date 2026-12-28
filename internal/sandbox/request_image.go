package sandbox

import "fmt"

// imageOf is the image a start request's containers run: the request's own, composed for its task by the engine alone
// (an image id), or the engine's when the request names none. A request image that is not an image id is refused.
func (e *Engine) imageOf(req Request) (string, error) {
	if req.Image == "" {
		return e.Image, nil
	}
	if !imageDigestPattern.MatchString(req.Image) {
		return "", fmt.Errorf("the request's image %q is not an image id", req.Image)
	}
	return req.Image, nil
}
