package tdd

import "regexp"

// A runner prints some objects with an identity that another process gives another value: an address or an identity
// hash. The recorded witness stays the raw text; only the gate's comparison of it with the re-run's reads each identity
// as a token. What the gate protects: both texts come from the same test of the same commit, run twice by Underswell's
// own observer, so an accepted difference can only hide a test whose output is not stable, never another test or
// another code. So no ordinary text of a value may be read as an identity. Recorded limit: a class that prints a hash
// it computes from its content (java.text.SimpleDateFormat and other JDK classes) looks as if it printed an identity.
// identityMark starts a token. It is a NUL byte, which the comparison refuses in a raw text.
var identityMark = string(rune(0))

// wordEnd is the regular expression's word boundary.
var wordEnd = string(rune(92)) + "b"

var (
	// The address in a Python representation (only where standing admits it) and a mock's id.
	pythonIdentity = regexp.MustCompile(" at 0x([0-9a-f]{6,16})" + wordEnd + "|" +
		"<(?:NonCallableMagicMock|NonCallableMock|MagicMock|AsyncMock|PropertyMock|Mock)" +
		"(?: (?:name|spec|spec_set)='[^'<>[:cntrl:]]*')* id='([0-9]+)'>")
	// The JVM's Object.toString of a class with a package and of an array; a lambda's class address, with or without
	// the object's hash, and the hash of an older lambda that has no address.
	jvmIdentity = regexp.MustCompile("(?:" + wordEnd + "(?:[a-z_][A-Za-z0-9_]*[.])+[A-Z][A-Za-z0-9_$]*|" +
		"[[]+(?:[ZBCSIJFD]|L[A-Za-z0-9_.$]+;))@([0-9a-f]{1,8})" + wordEnd + "|" +
		"[$][$]Lambda(?:[$][0-9]+)?(?:/0x([0-9a-f]{8,16})(?:@([0-9a-f]{1,8}))?|@([0-9a-f]{1,8}))" + wordEnd)
	// Go's and Rust's pointers have no text around them. Both heaps are placed at random, in 9 to 12 hex digits.
	pointerIdentity = regexp.MustCompile(wordEnd + "0x([0-9a-f]{9,12})" + wordEnd)

	// identityForms is by the observer's mode. Vitest (React, Angular) and TRX (C#) print no identity.
	identityForms = map[string]*regexp.Regexp{
		"pytest":          pythonIdentity,
		"surefire-java":   jvmIdentity,
		"surefire-kotlin": jvmIdentity,
		"gotest":          pointerIdentity,
		"libtest":         pointerIdentity,
	}
)
