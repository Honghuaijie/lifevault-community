//go:build !windows

package main

import "golang.org/x/sys/unix"

func setChildMemoryLimit(bytes int64) error {
	limit := &unix.Rlimit{Cur: uint64(bytes), Max: uint64(bytes)}
	return unix.Setrlimit(unix.RLIMIT_AS, limit)
}
