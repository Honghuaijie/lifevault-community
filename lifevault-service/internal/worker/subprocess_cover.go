package worker

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// SubprocessCoverProcessor keeps synchronous libvips calls outside the worker.
// CommandContext kills and reaps the child when the task loses its lease,
// times out, or the service receives SIGTERM.
type SubprocessCoverProcessor struct {
	Executable                                               string
	Kind                                                     string
	MaxInputBytes, MaxPixels, MaxOutputBytes, MaxMemoryBytes int64
	MaxDuration                                              time.Duration
}

func (p SubprocessCoverProcessor) ProcessCover(ctx context.Context, input, output string) (string, error) {
	if p.Kind != "image" && p.Kind != "video" {
		return "", fmt.Errorf("invalid cover process kind")
	}
	if p.Executable == "" {
		return "", fmt.Errorf("cover process executable is missing")
	}
	args := []string{"--cover-child", p.Kind, input, output,
		strconv.FormatInt(p.MaxInputBytes, 10), strconv.FormatInt(p.MaxPixels, 10),
		strconv.FormatInt(p.MaxOutputBytes, 10), strconv.FormatInt(p.MaxMemoryBytes, 10),
		strconv.FormatInt(int64(p.MaxDuration), 10)}
	cmd := exec.CommandContext(ctx, p.Executable, args...)
	configureCoverProcessGroup(cmd)
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("cover child failed: %w", err)
	}
	name := "thumbnail.jpg"
	if p.Kind == "video" {
		name = "cover.jpg"
	}
	target := filepath.Join(output, name)
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > p.MaxOutputBytes {
		return "", fmt.Errorf("cover child produced invalid output")
	}
	return target, nil
}
