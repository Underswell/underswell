// Package openrun is the tool set of an open attempt (product.Product.Open): the agent runs commands
// in the project's own container and reads and writes any of its files. It runs inside that container,
// which is the boundary; unlike internal/devtools it refuses nothing for its name.
package openrun

import (
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"time"
)

const (
	// Wait is how long one call of run waits: under the 60 s a client gives a tool call.
	Wait = 45 * time.Second
	// part, head and tail bound what one answer carries of a file or an output. JSON can make six
	// bytes of one, and the bridge's result cap is 256 KiB.
	part, head, tail = 32 << 10, 8 << 10, 24 << 10
	keep             = 32 << 20 // a log file holds between this and twice this
	ordinary         = "dev"    // the image's ordinary user, who owns the project folder
)

// Tools are the open tools over the project folder.
type Tools struct {
	dir, logs string
	wait      time.Duration
	keep      int64      // the newest bytes of a run's output that are kept
	user      *user.User // the ordinary user commands run as; nil: as the server itself
	runs      []*run     // run number n is runs[n-1]

	Commit func(message string) (string, error) // takes the changes to a task's work tree; nil: no task
}

// New makes the tools of the project folder dir; the whole output of each run is kept in logs.
func New(dir, logs string) (*Tools, error) {
	if err := os.MkdirAll(logs, 0o755); err != nil {
		return nil, fmt.Errorf("the folder of the run outputs: %w", err)
	}
	t := &Tools{dir: dir, logs: logs, wait: Wait, keep: keep}
	// Only root can run as another user. An image without dev runs everything as root.
	if u, err := user.Lookup(ordinary); err == nil && os.Getuid() == 0 {
		t.user = u
	}
	return t, nil
}

type arguments struct {
	Path, Content, Old, New, Command string
	Message                          string
	Offset, Limit, Number            int
	Stop                             bool
	AsRoot                           bool `json:"as_root"`
}

// Call runs the tool name with its JSON arguments and returns the text of the result. A command that
// ends with another code than 0 is a result, not an error.
func (t *Tools) Call(name string, args json.RawMessage) (string, error) {
	var a arguments
	if err := json.Unmarshal(args, &a); err != nil {
		return "", fmt.Errorf("the arguments of %s: %w", name, err)
	}
	switch name {
	case "run":
		return t.run(a)
	case "commit":
		if t.Commit == nil {
			return "", fmt.Errorf("there is no task to commit to here")
		}
		return t.Commit(a.Message)
	case "list_dir":
		return t.list(a.Path)
	case "read_file":
		return t.read(a.Path, max(a.Offset, 1), a.Limit)
	case "write_file":
		return t.write(t.path(a.Path), a.Content)
	case "replace_text":
		return t.replace(t.path(a.Path), a.Old, a.New)
	}
	return "", fmt.Errorf("unknown tool %q", name)
}
