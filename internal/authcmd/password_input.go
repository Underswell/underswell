package authcmd

import (
	"bufio"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
)

// maxPasswordLine is the longest accepted password (1024 bytes) plus a line end.
const maxPasswordLine = 1024 + 2

// readPassword reads the password from the terminal, typed twice with echo off, or from stdin. Only
// one final LF or CRLF is removed; all other bytes belong to the password.
func readPassword(in io.Reader, prompt io.Writer) ([]byte, error) {
	if f, ok := in.(*os.File); ok {
		if _, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS); err == nil {
			return readFromTerminal(f, prompt)
		}
	}
	data, err := io.ReadAll(io.LimitReader(in, maxPasswordLine+1))
	if err != nil {
		return nil, fmt.Errorf("read the password from stdin: %w", err)
	}
	if len(data) > maxPasswordLine {
		clear(data)
		return nil, errors.New("the password on stdin is longer than 1024 bytes")
	}
	line, err := oneLine(data)
	if err != nil {
		clear(data)
		return nil, err
	}
	return line, nil
}

func oneLine(data []byte) ([]byte, error) {
	line := data
	if n := len(line); n > 0 && line[n-1] == '\n' {
		line = line[:n-1]
		if n := len(line); n > 0 && line[n-1] == '\r' {
			line = line[:n-1]
		}
	}
	if len(line) == 0 {
		return nil, errors.New("no password: provide it on stdin or run this command in a terminal")
	}
	return line, nil
}

func readFromTerminal(f *os.File, prompt io.Writer) ([]byte, error) {
	fd := int(f.Fd())
	saved, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, fmt.Errorf("read the terminal settings: %w", err)
	}
	quiet := *saved
	quiet.Lflag &^= unix.ECHO
	quiet.Lflag |= unix.ICANON
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &quiet); err != nil {
		return nil, fmt.Errorf("turn echo off: %w", err)
	}
	restore := func() { _ = unix.IoctlSetTermios(fd, unix.TCSETS, saved) }
	defer restore()
	// An interrupt while echo is off must not leave the terminal without echo.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	stop := make(chan struct{})
	defer func() { signal.Stop(signals); close(stop) }()
	go func() {
		select {
		case <-signals:
			restore()
			os.Exit(130)
		case <-stop:
		}
	}()

	r := bufio.NewReaderSize(f, maxPasswordLine+1)
	read := func(label string) ([]byte, error) {
		fmt.Fprint(prompt, label)
		line, err := r.ReadSlice('\n')
		fmt.Fprintln(prompt)
		if err != nil {
			return nil, errors.New("the password line is missing or longer than 1024 bytes")
		}
		return oneLine(append([]byte(nil), line...))
	}
	first, err := read("Password for the first account: ")
	if err != nil {
		return nil, err
	}
	second, err := read("Type it again: ")
	if err != nil {
		clear(first)
		return nil, err
	}
	defer clear(second)
	if subtle.ConstantTimeCompare(first, second) != 1 {
		clear(first)
		return nil, errors.New("the two entries differ")
	}
	return first, nil
}
