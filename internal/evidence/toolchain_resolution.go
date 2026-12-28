package evidence

// The toolchain-resolution entry of the dynamic sandbox (design dyn-sandbox 4.4 and its rev2), written before the pin:
// the declarations in the form ("what value (file:line)"), the notices, the build tool, the policy revision, the
// requested and obtained versions, the base and its digest, the core, composed and extra runtime Ids, the offline
// probe, and the trust with its host (policy in slice 1).
const (
	KindToolchainResolution    = "toolchain-resolution"
	SubjectToolchainResolution = "toolchain/resolution"
)

// ToolchainResolution is the entry's payload.
type ToolchainResolution struct {
	Ecosystem, BuildTool, BuildToolVersion, PolicyRevision string
	Requested, Obtained, BaseRef, BaseDigest               string
	CoreID, ComposedID, Trust, TrustHost                   string
	Declared, Notices, ExtraRuntimes                       []string
	Pinned                                                 bool
	Probe                                                  map[string]string
}

func (r *ToolchainResolution) pairs() ([]string, []any) {
	return []string{"ecosystem", "build_tool", "build_tool_version", "policy_revision", "requested", "obtained", "declared",
			"notices", "extra_runtimes", "base_ref", "base_digest", "core_id", "composed_id", "trust", "trust_host", "pinned", "probe"},
		[]any{&r.Ecosystem, &r.BuildTool, &r.BuildToolVersion, &r.PolicyRevision, &r.Requested, &r.Obtained, &r.Declared,
			&r.Notices, &r.ExtraRuntimes, &r.BaseRef, &r.BaseDigest, &r.CoreID, &r.ComposedID, &r.Trust, &r.TrustHost, &r.Pinned, &r.Probe}
}

// Payload is the entry's JSON payload.
func (r ToolchainResolution) Payload() ([]byte, error) { return encode(r.pairs()) }
