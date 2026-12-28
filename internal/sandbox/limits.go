package sandbox

import (
	"errors"
	"regexp"
	"strconv"
	"time"
)

// Limits are the installation's limits of the sandbox and the verifier container, which run the product's
// tools: server start flags only, today's by default.
type Limits struct {
	CPUs        string        // --cpus
	Memory      string        // --memory and --memory-swap (no extra swap)
	TmpfsBytes  int           // /tmp, whole MiB; its pages count against Memory
	ToolTimeout time.Duration // a floor under every bounded exec's timeout; zero is none
}

// DefaultLimits are today's.
func DefaultLimits() Limits { return Limits{CPUs: cpus, Memory: memory, TmpfsBytes: ToolTmpfsBytes} }

var (
	cpusForm   = regexp.MustCompile("^[1-9][0-9]*([.][0-9]+)?$")
	memoryForm = regexp.MustCompile("^[1-9][0-9]*[mg]$")
)

// CheckLimits refuses a limit below today's, a /tmp that with the data tmpfs does not fit the memory, and a floor
// not above the observer's 600 s.
func CheckLimits(l Limits) error {
	c, _ := strconv.ParseFloat(l.CPUs, 64)
	m := SizeBytes(l.Memory)
	switch {
	case !cpusForm.MatchString(l.CPUs) || c < 2:
		return errors.New("sandbox cpus: a decimal of at least 2.0")
	case m < 2<<30:
		return errors.New("sandbox memory: <n>m or <n>g, at least 2g")
	case l.TmpfsBytes < ToolTmpfsBytes || l.TmpfsBytes%(1<<20) != 0 || int64(l.TmpfsBytes)+DataTmpfsBytes >= m:
		return errors.New("sandbox tmpfs: whole MiB, at least 768 MiB, with the data tmpfs under the memory")
	case l.ToolTimeout != 0 && l.ToolTimeout <= 600*time.Second:
		return errors.New("tool timeout: zero or above 600s")
	}
	return nil
}

// SizeBytes is the bytes of "<n>m" or "<n>g", 0 for any other form.
func SizeBytes(s string) int64 {
	n, err := strconv.ParseInt(s[:max(len(s)-1, 0)], 10, 64)
	if !memoryForm.MatchString(s) || err != nil || n > 1<<20 {
		return 0
	}
	if s[len(s)-1] == 'g' {
		return n << 30
	}
	return n << 20
}
