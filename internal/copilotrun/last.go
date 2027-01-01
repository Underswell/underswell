package copilotrun

import (
	"io"
	"os"
)

// Launcher runs one launch: only it holds the token. Program stays in the launcher's process
// group, so a stop that kills the group ends both.
type Launcher struct {
	TokenPath, Program, Otel, Usage string
	Proxy                           string
	Stdin                           io.Reader
	Stdout, Stderr                  io.Writer
}

// end writes the last line, only after a whole copy: no line, no good turn.
func (l Launcher) end(code int, failed *bool) {
	if *failed {
		return
	}
	var otel io.Reader
	if f, err := os.Open(l.Otel); err == nil {
		defer f.Close()
		otel = f
	}
	usage, _ := os.ReadFile(l.Usage)
	_, err := l.Stdout.Write(EndLine(code, otel, usage))
	*failed = err != nil
}
