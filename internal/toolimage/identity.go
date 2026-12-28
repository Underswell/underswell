package toolimage

// The two identities of the sandbox and verifier containers (images/sandbox/Dockerfile.d1): the sandbox runs as
// 10002:10100 and the verifier as 10004:10004. The fixed-image route has them in /etc/passwd and /etc/group, so
// os/user, whoami, npm and git find a name for the running uid. The composed image has no RUN step to add them, so the
// build context carries the two files whole and one COPY puts them over the base's: the same two accounts, home /tmp,
// no login shell.
const (
	// IdentityPasswd is the composed image's /etc/passwd: the system accounts a tool may look up, and the two job accounts.
	IdentityPasswd = "root:x:0:0:root:/root:/bin/sh" + nl +
		"daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin" + nl +
		"nobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin" + nl +
		"uwsandbox:x:10002:10100::/tmp:/usr/sbin/nologin" + nl +
		"uwverifier:x:10004:10004::/tmp:/usr/sbin/nologin" + nl
	// IdentityGroup is the composed image's /etc/group: the primary groups of those accounts.
	IdentityGroup = "root:x:0:" + nl + "daemon:x:1:" + nl + "nogroup:x:65534:" + nl + "uwshared:x:10100:" + nl + "uwverify:x:10004:" + nl
)

// identityLines are the Dockerfile's two plain COPY of the context files (a layer each, no RUN step).
var identityLines = []string{"COPY passwd /etc/passwd", "COPY group /etc/group"}

// identityFiles are the two context files of every composed build.
func identityFiles() []contextFile {
	return []contextFile{{"passwd", 0o644, IdentityPasswd}, {"group", 0o644, IdentityGroup}}
}
