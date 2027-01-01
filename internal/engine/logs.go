package engine

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

// DockerLogs follows the standard output of a container with `docker logs --follow`. It
// is the real Streamer; tests use a fake. Standard error is not part of the stream: the
// identity script writes the CLI's own errors there, and the engine reads them after the
// run.
type DockerLogs struct{}

type logStream struct {
	cmd    *exec.Cmd
	stdout io.ReadCloser
	once   sync.Once
	closed error // what the one Wait said
}

// Follow starts `docker logs --follow <container>` and returns its standard output. Close
// stops the command.
func (DockerLogs) Follow(ctx context.Context, container string) (io.ReadCloser, error) {
	cmd := exec.CommandContext(ctx, "docker", "logs", "--follow", container)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("docker logs pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("docker logs: %w", err)
	}
	return &logStream{cmd: cmd, stdout: stdout}, nil
}

func (l *logStream) Read(p []byte) (int, error) { return l.stdout.Read(p) }

// End waits for a follower whose stream has ended and says whether it ended badly by itself.
func (l *logStream) End() error {
	l.wait()
	return l.closed
}

// A cancel and the reader's own close can meet: a command is waited for once.
func (l *logStream) wait() { l.once.Do(func() { l.closed = l.cmd.Wait() }) }

func (l *logStream) Close() error {
	if l.cmd.Process != nil {
		_ = l.cmd.Process.Kill() // before the wait: an End that waits ends with it
	}
	l.wait()
	return nil
}

// endOf is how a followed stream ended; a reader that does not say has ended well.
func endOf(rd io.Closer) error {
	if f, ok := rd.(interface{ End() error }); ok {
		return f.End()
	}
	return nil
}
