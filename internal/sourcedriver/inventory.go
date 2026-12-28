package sourcedriver

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// inventory streams ls-tree's NUL records and refuses anything but ordinary files, links and
// submodule entries at safe paths, before the work repository exists. Memory is bounded by one record.
func (d *driver) inventory(argv []string) error {
	const step = "inventory tracked paths"
	c := d.child(step, argv)
	pr, pw := io.Pipe()
	records := &counter{w: pw}
	c.cmd.Stdout = records // the records are data, read as they come; only stderr is diagnostics
	if err := c.cmd.Start(); err != nil {
		return d.settle(c, err)
	}
	done := make(chan error, 1)
	go func() {
		err := c.cmd.Wait()
		_ = pw.CloseWithError(err)
		done <- err
	}()
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024)
	sc.Split(splitNUL)
	var bad error
	for sc.Scan() {
		if bad == nil {
			bad = checkInventoryRecord(sc.Text())
		}
	}
	if bad == nil {
		bad = sc.Err()
	}
	_, _ = io.Copy(io.Discard, pr)
	err := <-done
	// The records went to the scanner, not to the bounded collector: they are data, and only
	// stderr counts against the diagnostic cap. Their size is reported on its own.
	d.rep.InventoryBytes = records.n
	if err := d.settle(c, err); err != nil {
		return err
	}
	if bad != nil {
		return fmt.Errorf("%s: %w", step, bad)
	}
	return nil
}

// indexFlags streams ls-files -v: the listing is data, not kept, so it has no total cap.
func (d *driver) indexFlags(step string, argv []string) error {
	c := d.child(step, argv)
	pr, pw := io.Pipe()
	lines := &counter{w: pw}
	c.cmd.Stdout = lines
	if err := c.cmd.Start(); err != nil {
		return d.settle(c, err)
	}
	done := make(chan error, 1)
	go func() {
		err := c.cmd.Wait()
		_ = pw.CloseWithError(err)
		done <- err
	}()
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024)
	var bad error
	for sc.Scan() {
		if line := sc.Text(); bad == nil && line != "" && !strings.HasPrefix(line, "H ") {
			bad = fmt.Errorf("%s: an index entry is not an ordinary tracked file", step)
		}
	}
	if bad == nil && sc.Err() != nil {
		bad = fmt.Errorf("%s: %w", step, sc.Err())
	}
	_, _ = io.Copy(io.Discard, pr)
	err := d.settle(c, <-done)
	d.rep.Diagnostics[len(d.rep.Diagnostics)-1].Stdout = lines.n
	if err != nil {
		return err
	}
	return bad
}

func splitNUL(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return 0, nil, errors.New("ls-tree record without its NUL terminator")
	}
	return 0, nil, nil
}

var inventoryRecord = regexp.MustCompile(`^(100644 blob|100755 blob|120000 blob|160000 commit) [0-9a-f]{40}\t(.+)$`)

// checkInventoryRecord accepts one ls-tree record of an ordinary file, a link or a submodule entry
// at a safe relative path. Git writes a link's text and leaves a submodule's folder empty.
func checkInventoryRecord(rec string) error {
	m := inventoryRecord.FindStringSubmatch(rec)
	if m == nil {
		return errors.New("an entry is not an ordinary file, a link or a submodule (another mode)")
	}
	for _, part := range strings.Split(m[2], "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return errors.New("an entry has an unsafe path")
		}
	}
	return nil
}
