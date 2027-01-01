package installcli

import (
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"

	"underswell/internal/hostarch"
)

//go:embed identity-claude.Dockerfile
var claudeDockerfile string

//go:embed identity-codex.Dockerfile
var codexDockerfile string

//go:embed identity-opencode.Dockerfile
var opencodeDockerfile string

//go:embed identity-copilot.Dockerfile
var copilotDockerfile string

// pinMark is a name of the embedded text that was not replaced.
var pinMark = regexp.MustCompile("@[A-Z0-9_]+@")

// identityTag names the identity image of this release on this machine by its build key: anything that
// the build reads or is made from gives another tag.
func identityTag(m Images, p provider) string {
	key, _ := identityKey(hostarch.Here, m, p) // identityImage refuses the error before it uses the tag
	return "uw-identity-" + p.Name + ":" + key
}

// localBase is how a login names the base on this machine (I-20): a tag of the base's own name that
// carries its digest, and that tag pinned by the digest. BuildKit takes an image the daemon holds
// by name:tag and checks it against the digest, so a release whose registry never answers (an
// offline package) builds with no registry lookup, and a tag that names another image fails the
// build instead of changing the base.
func localBase(base string) (tag, ref string) {
	name, digest, _ := strings.Cut(base, "@")
	tag = name + ":" + strings.Replace(digest, ":", "-", 1)
	return tag, tag + "@" + digest
}

// dockerfile is the text a login builds p's identity image from: the embedded file with the
// base of this build, named as localBase names it, and the pins. It has no context: nothing of
// the machine enters the image.
func dockerfile(m Images, p provider) (string, error) {
	return dockerfileOn(hostarch.Here, m, p)
}

// dockerfileOn is that text with the vendors' files of arch.
func dockerfileOn(arch hostarch.Arch, m Images, p provider) (string, error) {
	claudeSum, claudeAt, codex, opencode := claudeSHA256, claudeURL, codexPin, opencodePin
	if arch == hostarch.ARM64 {
		claudeSum, claudeAt, codex, opencode = claudeARM64SHA256, claudeARM64URL, codexARM64Pin, opencodeARM64Pin
	}
	_, base := localBase(m.Base)
	pairs := []string{"@BASE@", base}
	text, pin := claudeDockerfile, codex
	if p.Name == "claude" {
		pairs = append(pairs, "@SHA256@", claudeSum, "@URL@", claudeAt)
	} else {
		text = codexDockerfile
		if p.Name == "opencode" {
			text, pin = opencodeDockerfile, opencode
		}
		if p.Name == "copilot" {
			if text, pin = copilotDockerfile, copilotPin; arch == hostarch.ARM64 {
				pin = copilotARM64Pin
			}
		}
		sum, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(pin["NPM_INTEGRITY"], "sha512-"))
		if err != nil || len(sum) != 64 {
			return "", errors.New("the " + p.Name + " pin's NPM_INTEGRITY is not a sha512")
		}
		pairs = append(pairs, "@NPM_SHA512@", hex.EncodeToString(sum))
		for key, value := range pin {
			pairs = append(pairs, "@"+key+"@", value)
		}
	}
	text = strings.NewReplacer(pairs...).Replace(text)
	if pinMark.MatchString(text) {
		return "", errors.New("the identity image's text has a placeholder left")
	}
	return text, nil
}
