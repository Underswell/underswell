package main

import "io"

// runPins collects the pins on this host and writes them in one piece, only when whole.
func runPins(w io.Writer) error { return writePins(w, pinsHost) }

func writePins(w io.Writer, hostOf func() (pinHost, error)) error {
	host, err := hostOf()
	if err != nil {
		return err
	}
	text, err := collectPins(host)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, text)
	return err
}
