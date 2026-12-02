//go:build windows

package main

import "errors"

func setChildMemoryLimit(int64) error { return errors.New("cover child is unsupported on Windows") }
