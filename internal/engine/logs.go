package engine

import (
	"context"
	"fmt"
	"io"
	"os/exec"
)

// DockerLogs follows the standard output of a container with `docker logs --follow`. It
// is the real Streamer; tests use a fake. Standard error is not part of the stream: the
// identity script writes the CLI's own errors there, and the engine reads them after the
// run.
type DockerLogs struct{}

type logStream struct {
	cmd    *exec.Cmd
	stdout io.ReadCloser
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

func (l *logStream) Close() error {
	if l.cmd.Process != nil {
		_ = l.cmd.Process.Kill()
	}
	_ = l.cmd.Wait()
	return nil
}
