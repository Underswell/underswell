package prep

// The stages of the dynamic sandbox a refusal comes from: reading the build files against the toolchain policy,
// composing the image (pull, build, probe), the tools step, and the preparation.
const (
	StageResolve = "resolve"
	StageCompose = "compose"
	StageTools   = "tools"
	StagePrepare = "prepare"
)

// classes name the refusals of each stage by a mark of their text, the first that matches, with what can be done.
var classes = []struct{ stage, mark, name, hint string }{
	{StageResolve, "toolchain: the image host ", "image-host-untrusted", "the owner trusts the registry host (underswell images trust HOST), or the project uses an image of the toolchain policy"},
	{StageCompose, "(toomanyrequests)", "registry-rate-limit", "create the task again later, or configure an image mirror"},
	{StageCompose, "toolimage: the owner denied", "policy-denied-digest", "the toolchain policy denies this digest; the owner may change the policy"},
	{StageCompose, "gave another digest", "policy-pin-mismatch", "the registry no longer serves the pinned digest; the owner may change the pin"},
	{StageCompose, "toolimage: the probe", "probe-failed", "the composed image lacks a tool the sandbox needs, or its toolchain is not the one asked for"},
	{StageCompose, "toolimage: the pull", "pull-failed", "the registry was not reached or refused the image"},
	{StageCompose, "toolimage: ", "compose-failed", "the composed image was not built or did not pass its checks"},
	{StageTools, "does not match the", "tool-checksum-mismatch", "the distribution is not the publisher's; nothing was kept"},
	{StageTools, "prep: unpacking", "tool-unpack-failed", "the distribution's archive holds what the tools step refuses"},
	{StageTools, "prep: the tools step", "tool-fetch-failed", "the distribution was not fetched from its publisher's hosts"},
	{StagePrepare, "did not run within", "prepare-timeout", "the preparation ran out of its time; an owner setting bounds it"},
	{StagePrepare, "prep: the cache entry", "prepare-cache-refused", "the recipe left a link, a special file or a closed file in the cache"},
	{StagePrepare, "prep: the recipe", "prepare-recipe-failed", "the build tool failed while it fetched the dependencies"},
}
