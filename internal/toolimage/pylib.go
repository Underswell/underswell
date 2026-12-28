package toolimage

// A project's checks may start a Python with a PYTHONPATH of its own, which drops the prepared packages the observer's
// PYTHONPATH names. A .pth file in the interpreter's site-packages puts their directory at the end of sys.path of every
// Python of the composed image that reads site: a plain path line, so nothing runs and no .pth inside that directory is
// read. The project's own source stays ahead of it.
const (
	pylibPth  = "/opt/uw/pylib" + nl
	pylibLine = "COPY pysite/ /usr/local/lib/"
)

// pythonMinors are the versions of the python image row of products/toolchain-policy.tsv: the context carries the file for
// each, so the one COPY needs no version of the image.
var pythonMinors = []string{"3.12", "3.13", "3.14", "3.15"}

// pylibFiles are the context files of s besides the others: the .pth of each version for a Python image, else none.
func pylibFiles(s Spec) []contextFile {
	var files []contextFile
	if s.Ecosystem == "python" {
		for _, v := range pythonMinors {
			files = append(files, contextFile{"pysite/python" + v + "/site-packages/uw-pylib.pth", 0o644, pylibPth})
		}
	}
	return files
}
