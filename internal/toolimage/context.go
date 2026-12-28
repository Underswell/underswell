package toolimage

// Net4xFile is the targets file's name in a .NET build's context; the Dockerfile copies it with a plain COPY.
const Net4xFile = "net4x.targets"

// contextFile is a file of a composed build's context.
type contextFile struct {
	Name string
	Mode int64
	Body string
}

// contextFiles are the files, besides the Dockerfile, that the Dockerfile of s names: the two identity files of every image,
// then the targets file of a .NET image or the .pth files of a Python one.
func contextFiles(s Spec) []contextFile {
	files := identityFiles()
	if s.Ecosystem == "dotnet" {
		files = append(files, contextFile{Net4xFile, 0o644, Net4xTargets})
	}
	return append(files, pylibFiles(s)...)
}
