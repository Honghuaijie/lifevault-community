//go:build darwin

package main

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

var errNotTerminal = errors.New("stdin is not a terminal")

func readPasswordWithoutEcho(file *os.File) (string, error) {
	fd := int(file.Fd())
	state, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		if errors.Is(err, unix.ENOTTY) {
			return "", errNotTerminal
		}
		return "", err
	}

	updated := *state
	updated.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TIOCSETA, &updated); err != nil {
		return "", err
	}
	defer unix.IoctlSetTermios(fd, unix.TIOCSETA, state)

	buf := make([]byte, 256)
	n, err := file.Read(buf)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(buf[:n]), "\r\n"), nil
}
