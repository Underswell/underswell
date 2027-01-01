package installcli

// The vendors' command lines a login builds into the identity images, as images/claude-code.pin, images/codex.pin
// and images/opencode.pin pin them: the package's own check fails when a value here is not the repository's.
// Claude Code comes from the vendor's release host, whose signed manifest carries the pinned SHA-256
// (docs/findings/2026-12-22-claude-code-2.1.355.md).
const (
	claudeVersion = "2.1.355"
	claudeSHA256  = "74c5538dddbdbacc701f55ada9b49f5b28790929678fcefe7e2e0c0331e48eb2"
	claudeURL     = "https://downloads.claude.ai/claude-code-releases/" + claudeVersion + "/linux-x64/claude"
)

// codexPin is images/codex.pin, key by key.
var codexPin = map[string]string{
	"VERSION":             "0.174.0",
	"SHA256":              "3ad531ae35b6619a9a6545d8d337aefb6efe9a63c7595da813a2c1e837944c1f",
	"GITHUB_URL":          "https://github.com/openai/codex/releases/download/rust-v0.174.0/codex-x86_64-unknown-linux-musl.tar.gz",
	"GITHUB_ASSET":        "codex-x86_64-unknown-linux-musl.tar.gz",
	"GITHUB_ASSET_SHA256": "f724403204e9c42ce4d4f7d4a3de15b1d7aadb267cd0dd86e1f8d6e6da54aca1",
	"GITHUB_MEMBER":       "codex-x86_64-unknown-linux-musl",
	"NPM_VERSION":         "0.174.0-linux-x64",
	"NPM_URL":             "https://registry.npmjs.org/@openai/codex/-/codex-0.174.0-linux-x64.tgz",
	"NPM_INTEGRITY":       "sha512-QLkH+KleMFfkEZpVojdhbJkjSKpVi01CHu43KM8aeQ/prbp+6q1184cs061kFRdpSVI94xnKG85+iVfXAj0L8Q==",
	"NPM_MEMBER":          "package/vendor/x86_64-unknown-linux-musl/bin/codex",
}

// opencodePin is images/opencode.pin, key by key.
var opencodePin = map[string]string{
	"VERSION":             "1.19.6",
	"SHA256":              "aab0a58cd7fc5a1f17495b76c08e79989d331653d8b63156aca2f6e9e36d1173",
	"GITHUB_URL":          "https://github.com/anomalyco/opencode/releases/download/v1.19.6/opencode-linux-x64.tar.gz",
	"GITHUB_ASSET":        "opencode-linux-x64.tar.gz",
	"GITHUB_ASSET_SHA256": "47734e08968b30cc22a0bffb6d9feeed76ad4aa743213a12122040392d09a057",
	"GITHUB_MEMBER":       "opencode",
	"NPM_VERSION":         "1.19.6",
	"NPM_URL":             "https://registry.npmjs.org/opencode-linux-x64/-/opencode-linux-x64-1.19.6.tgz",
	"NPM_INTEGRITY":       "sha512-SUQS023u46+2+wMUej1Cm8VSFpHUd2c6cO4m2r7suRaCgrdIjR1iXr7ebl31xb/gHzaYS65xnj1fxRqHpzhU1A==",
	"NPM_MEMBER":          "package/bin/opencode",
}

// The same three for arm64 (images/arm64), of the same versions.
const (
	claudeARM64SHA256 = "9122e782be1afe2477fc686d38ef821670a92d5a9ae1b7a24835bf924b4d9947"
	claudeARM64URL    = "https://downloads.claude.ai/claude-code-releases/" + claudeVersion + "/linux-arm64/claude"
)

// codexARM64Pin is images/arm64/codex.pin, key by key.
var codexARM64Pin = map[string]string{
	"VERSION":             "0.174.0",
	"SHA256":              "33a9518a5c8a23bb9e6706f57dae81db0dd48c2f7defd024edb3e060411806f7",
	"GITHUB_URL":          "https://github.com/openai/codex/releases/download/rust-v0.174.0/codex-aarch64-unknown-linux-musl.tar.gz",
	"GITHUB_ASSET":        "codex-aarch64-unknown-linux-musl.tar.gz",
	"GITHUB_ASSET_SHA256": "0e9d1672dababe7ff0acdb78126d44faefaba7481805e7f1adad6f96e371275f",
	"GITHUB_MEMBER":       "codex-aarch64-unknown-linux-musl",
	"NPM_VERSION":         "0.174.0-linux-arm64",
	"NPM_URL":             "https://registry.npmjs.org/@openai/codex/-/codex-0.174.0-linux-arm64.tgz",
	"NPM_INTEGRITY":       "sha512-CtIXduWiXm0+Nx1W2KAb0dtgs7WFm5acm8Je/eVqLbVqLIqmRCGZh9kMlGo66Uq+55SudhPpwjSTIeFBe/cmzw==",
	"NPM_MEMBER":          "package/vendor/aarch64-unknown-linux-musl/bin/codex",
}

// opencodeARM64Pin is images/arm64/opencode.pin, key by key.
var opencodeARM64Pin = map[string]string{
	"VERSION":             "1.19.6",
	"SHA256":              "0dc19cfbfaa07fbde5a8b574aab2319e898e2215a138618d7a7bd41ae7dee567",
	"GITHUB_URL":          "https://github.com/anomalyco/opencode/releases/download/v1.19.6/opencode-linux-arm64.tar.gz",
	"GITHUB_ASSET":        "opencode-linux-arm64.tar.gz",
	"GITHUB_ASSET_SHA256": "5b68c1f4c5e75b4134e664cc8f36d634d64208d4fcfe5bcf3b48bab699c2dbac",
	"GITHUB_MEMBER":       "opencode",
	"NPM_VERSION":         "1.19.6",
	"NPM_URL":             "https://registry.npmjs.org/opencode-linux-arm64/-/opencode-linux-arm64-1.19.6.tgz",
	"NPM_INTEGRITY":       "sha512-WnlZe6BgxKMeauniWrfiKNSq2tkz4FGwAdsBMeN5WPwsxURVu6Qm2eQuv1SvmJYGEmNKxyVfX3m1worvcP+c9Q==",
	"NPM_MEMBER":          "package/bin/opencode",
}

// copilotPin is images/copilot.pin, key by key. No provider of the table is named copilot yet, so
// no login or upgrade reads it.
var copilotPin = map[string]string{
	"VERSION":             "1.0.129",
	"SHA256":              "d1eadd609a339dfd7131a677b375885dee1eeedf27fffe93c06a40d1db0a5bb3",
	"GITHUB_URL":          "https://github.com/github/copilot-cli/releases/download/v1.0.129/copilot-linux-x64.tar.gz",
	"GITHUB_ASSET":        "copilot-linux-x64.tar.gz",
	"GITHUB_ASSET_SHA256": "b505a3226876543e5f24a20fe00916b80ece8d349a78e7ab6d37dcb368bddf87",
	"GITHUB_MEMBER":       "copilot",
	"NPM_VERSION":         "1.0.129",
	"NPM_URL":             "https://registry.npmjs.org/@github/copilot-linux-x64/-/copilot-linux-x64-1.0.129.tgz",
	"NPM_INTEGRITY":       "sha512-1LcDFLzfkcIRhGK4nyaPLaASjb28THwld+Q1ZLLihVL1ok1AjRk0y7BRzvVvaefQnd1nDTAybAuq/6/XGqw8Rw==",
	"NPM_MEMBER":          "package/copilot",
}

// copilotARM64Pin is images/arm64/copilot.pin, key by key.
var copilotARM64Pin = map[string]string{
	"VERSION":             "1.0.129",
	"SHA256":              "c32e59c1b1b881c8110b4fd6a80d3cb0069374a5f21741fb6e0fe75fa8016d71",
	"GITHUB_URL":          "https://github.com/github/copilot-cli/releases/download/v1.0.129/copilot-linux-arm64.tar.gz",
	"GITHUB_ASSET":        "copilot-linux-arm64.tar.gz",
	"GITHUB_ASSET_SHA256": "cf54443fc1a324fa72eb1a5a94f22f622252b54bf43af7c9d8e892f155ea6701",
	"GITHUB_MEMBER":       "copilot",
	"NPM_VERSION":         "1.0.129",
	"NPM_URL":             "https://registry.npmjs.org/@github/copilot-linux-arm64/-/copilot-linux-arm64-1.0.129.tgz",
	"NPM_INTEGRITY":       "sha512-5kkwnnEWwznzaC6Bc/75+a9K6KQXs2bPmi30ga4cdiyp9AAinluh3ewnQLq7Qs65U1MC8Ro8HQE56+LwDMvmZA==",
	"NPM_MEMBER":          "package/copilot",
}

// copilotAllowlist are the two hosts of images/proxy/allowlist.copilot.
var copilotAllowlist = []string{"api.github.com:443", "api.individual.githubcopilot.com:443"}
