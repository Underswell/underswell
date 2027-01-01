package copilotrun

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"

	"underswell/internal/bridgetools"
	"underswell/internal/streamwatch"
)

func watch(r io.Reader, launch, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	if _, err := Argv(launch, model); err != nil {
		return streamwatch.Verdict{}, err
	}
	w := &watcher{launch: launch, model: strings.TrimPrefix(model, "copilot/")}
	if launch != "login" {
		for _, n := range bridgetools.NamesFor(launch == "open") {
			w.tools = append(w.tools, bridgetools.ServerName+"-"+n)
		}
	}
	br := bufio.NewReader(r)
	for {
		line, err := streamwatch.ReadEvent(br)
		var viol *streamwatch.Violation
		if errors.Is(err, streamwatch.ErrTooLarge) {
			viol = stop("event-too-large", []byte(`"(over the cap)"`), "an event is over the cap")
		} else if line = bytes.TrimSpace(line); len(line) > 0 {
			viol = w.event(line)
		}
		if viol != nil {
			w.v.Events++
			w.v.Violation = viol
			kill(*viol)
			return w.v, nil
		}
		if len(line) > 0 {
			w.v.Events++
		}
		if errors.Is(err, io.EOF) {
			return w.v, nil
		} else if err != nil {
			return w.v, err
		}
	}
}

// Watch judges a task's stream, OpenWatch an open turn's, LoginWatch the login's question.
func Watch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return watch(r, "task", model, kill)
}
