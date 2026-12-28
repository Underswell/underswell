package evidence

import "errors"

// DecodeToolchainResolution decodes a payload of exactly the seventeen keys: digests in sha256 form, the ecosystem,
// requested version, base and policy revision present, and a trust host exactly when the trust is not policy.
func DecodeToolchainResolution(payload []byte) (ToolchainResolution, error) {
	var r ToolchainResolution
	k, f := r.pairs()
	if err := object(payload, k, f...); err != nil {
		return ToolchainResolution{}, errors.New("the toolchain-resolution payload: " + err.Error())
	}
	ok := r.Ecosystem != "" && r.Requested != "" && r.BaseRef != "" && r.PolicyRevision != ""
	for _, d := range append([]string{r.BaseDigest, r.CoreID, r.ComposedID}, r.ExtraRuntimes...) {
		ok = ok && digestForm.MatchString(d)
	}
	switch r.Trust {
	case "policy":
		ok = ok && r.TrustHost == ""
	case "untrusted-publisher", "insecure-transport":
		ok = ok && r.TrustHost != ""
	default:
		ok = false
	}
	if !ok {
		return ToolchainResolution{}, errors.New("the toolchain-resolution payload holds an empty, malformed or inconsistent value")
	}
	return r, nil
}
