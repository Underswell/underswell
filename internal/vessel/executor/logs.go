package executor

import (
	"io"
	"os"

	"underswell/internal/vessel/wire"
)

// Head reads the first limit bytes of a log file with its total size; a missing file is an empty log.
func Head(path string, limit int64) wire.Log {
	f, err := os.Open(path)
	if err != nil {
		return wire.Log{}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return wire.Log{}
	}
	head, _ := io.ReadAll(io.LimitReader(f, limit))
	return wire.Log{Head: head, Total: info.Size(), Retained: int64(len(head)), Truncated: info.Size() > int64(len(head))}
}
