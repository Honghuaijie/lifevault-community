//go:build !darwin && !linux

package main

import (
	"errors"
	"os"
)

var errNotTerminal = errors.New("stdin is not a terminal")

func readPasswordWithoutEcho(*os.File) (string, error) {
	return "", errNotTerminal
}
