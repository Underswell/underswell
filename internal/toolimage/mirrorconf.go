package toolimage

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"unicode"
	"unicode/utf8"
)

// config is the pull's whole docker configuration: the one registry host of the mirror with its credential, and nothing
// else (no credential store, no helper, no other registry). With no credential the host still has an empty entry: the
// docker CLI (29.10.1, config.LoadDefaultConfigFile) looks for a platform credential store only when the file holds no
// auth at all, so a file with an entry is never given one.
func (m Mirror) config(host string) ([]byte, error) {
	auths := map[string]map[string]string{}
	switch {
	case len(m.Secret) == 0 && m.User == "":
		auths[host] = map[string]string{}
	case len(m.Secret) < 4 || len(m.Secret) > 4096 || !utf8.Valid(m.Secret) || bytes.IndexFunc(m.Secret, unicode.IsControl) >= 0 ||
		(m.User != "" && !userForm.MatchString(m.User)):
		return nil, errors.New("toolimage: the image mirror's credential cannot be used")
	case m.User != "":
		pair := append(append([]byte(m.User), ':'), m.Secret...)
		auths[host] = map[string]string{"auth": base64.StdEncoding.EncodeToString(pair)}
		clear(pair)
	default:
		auths[host] = map[string]string{"registrytoken": string(m.Secret)}
	}
	return json.Marshal(map[string]any{"auths": auths})
}
