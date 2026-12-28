package sourcedriver

// DiagnosticCap is the most a Git child may write on each of its streams, 64 KiB (provisional; past
// half of it, the limit goes back to the owner). A stream that passes it is truncated, and a
// truncation fails the preparation.
const DiagnosticCap = 64 * 1024

// bounded keeps the first cap bytes written to it and counts them all.
type bounded struct {
	cap   int
	buf   []byte
	total int64
}

func (b *bounded) Write(p []byte) (int, error) {
	b.total += int64(len(p))
	if room := b.cap - len(b.buf); room > 0 {
		b.buf = append(b.buf, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

func (b *bounded) truncated() bool { return b.total > int64(b.cap) }

// counter counts the bytes that pass through it to w.
type counter struct {
	w interface{ Write([]byte) (int, error) }
	n int64
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
