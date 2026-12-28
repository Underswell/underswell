package evidence

// The dependency-preparation entry of the dynamic sandbox, written after a preparation and before the pin. Sources are
// names, never credentials; Denied counts the hosts the proxy denied (recorded, not fatal by themselves); Excluded the
// packages a project setting left out.
const (
	KindDependencyPreparation    = "dependency-preparation"
	SubjectDependencyPreparation = "deps/preparation"
)

// DependencyPreparation is the entry's payload.
type DependencyPreparation struct {
	Key, Volume, Ecosystem, BuildTool, BuildToolVersion string
	ToolSHA256, Recipe, SourcesRevision                 string
	ContentDigest, ArtifactDigest                       string
	Inputs, Sources, Excluded, Notices                  []string
	Denied                                              map[string]int
	Artifacts, Exit                                     int
	SizeBytes                                           int64
	Seconds                                             float64
}

func (p *DependencyPreparation) pairs() ([]string, []any) {
	return []string{"key", "volume", "ecosystem", "build_tool", "build_tool_version", "tool_sha256", "recipe", "sources_revision",
			"content_digest", "artifact_digest", "inputs", "sources", "excluded", "notices", "denied", "artifacts", "exit", "size_bytes", "seconds"},
		[]any{&p.Key, &p.Volume, &p.Ecosystem, &p.BuildTool, &p.BuildToolVersion, &p.ToolSHA256, &p.Recipe, &p.SourcesRevision,
			&p.ContentDigest, &p.ArtifactDigest, &p.Inputs, &p.Sources, &p.Excluded, &p.Notices, &p.Denied, &p.Artifacts, &p.Exit, &p.SizeBytes, &p.Seconds}
}

// Payload is the entry's JSON payload.
func (p DependencyPreparation) Payload() ([]byte, error) { return encode(p.pairs()) }
