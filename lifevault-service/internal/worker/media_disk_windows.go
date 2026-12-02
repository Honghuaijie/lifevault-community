//go:build windows

package worker

import (
	"errors"
	"os"
)

var errUnsupportedWorkerPlatform = errors.New("media worker disk locking is unsupported on Windows; run the worker on Linux")

func freeDiskBytes(string) (int64, error)   { return 0, errUnsupportedWorkerPlatform }
func lockTempRoot(string) (*os.File, error) { return nil, errUnsupportedWorkerPlatform }
