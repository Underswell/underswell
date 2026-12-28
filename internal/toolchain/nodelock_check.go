package toolchain

// CheckNodeLock checks the lock file the install reads, before any container: tool is the build tool DetectNode gave (npm,
// pnpm, yarn or yarn-berry), file the lock file's path in the repository and data its content. A package that is no registry
// tarball with an integrity hash (a link, a git or file or workspace source, a foreign host, plain http) is a *Refusal
// naming the file, the line and the source.
func CheckNodeLock(tool, file string, data []byte) error {
	c := &lockCheck{tool: tool, file: file}
	switch tool {
	case "npm":
		npmLock(c, data)
	case "pnpm":
		pnpmLock(c, data)
	case "yarn":
		yarnLock(c, data)
	case "yarn-berry":
		berryLock(c, data)
	default:
		c.fail(1, "the build tool "+tool, "it has no lock file check: the install takes npm, pnpm and yarn only")
	}
	return c.err()
}
