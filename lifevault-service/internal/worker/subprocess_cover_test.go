package worker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSubprocessCoverStopsOnTaskDeadline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix executable script required")
	}
	command := filepath.Join(t.TempDir(), "slow-cover")
	if err := os.WriteFile(command, []byte("#!/bin/sh\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := (SubprocessCoverProcessor{Executable: command, Kind: "image", MaxOutputBytes: 1024}).ProcessCover(ctx, "input", t.TempDir())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error=%v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("child did not stop promptly")
	}
}

func TestSubprocessCoverKillsGrandchildren(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix process groups required")
	}
	command := filepath.Join(t.TempDir(), "grandchild-cover")
	if err := os.WriteFile(command, []byte("#!/bin/sh\n(sleep 1; touch \"$4/orphan\") &\nwait\n"), 0700); err != nil {
		t.Fatal(err)
	}
	output := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := (SubprocessCoverProcessor{Executable: command, Kind: "video", MaxOutputBytes: 1024}).ProcessCover(ctx, "input", output)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error=%v", err)
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(output, "orphan")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("grandchild survived cancellation: %v", err)
	}
}
