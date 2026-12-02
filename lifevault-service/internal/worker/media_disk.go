package worker

import (
	"fmt"
	"math"
	"path/filepath"
	"time"
)

// The first release admits one job at a time per temp root. A process lock
// makes the disk admission calculation valid across accidental double starts.
type MediaV2Options struct {
	TempRoot                                                      string
	MinFreeBytes, WorkspaceBytes, MaxOriginalBytes, MaxCoverBytes int64
	Retention, Lease, Heartbeat, Timeout                          time.Duration
}

func (o MediaV2Options) Validate() error {
	if !filepath.IsAbs(o.TempRoot) || o.MinFreeBytes <= 0 || o.WorkspaceBytes <= 0 || o.MaxOriginalBytes <= 0 || o.MaxCoverBytes <= 0 {
		return fmt.Errorf("media v2 requires explicit positive disk and size limits and an absolute temp root")
	}
	if o.MaxOriginalBytes > math.MaxInt64-o.MaxCoverBytes || o.WorkspaceBytes < o.MaxOriginalBytes+o.MaxCoverBytes {
		return fmt.Errorf("workspace budget cannot hold original and cover")
	}
	if o.Lease <= 0 || o.Heartbeat <= 0 || o.Heartbeat >= o.Lease/3 || o.Timeout <= 0 || o.Retention <= o.Timeout+15*time.Second {
		return fmt.Errorf("invalid media lease, heartbeat or retention")
	}
	return nil
}
func (o MediaV2Options) checkDisk() error {
	free, err := freeDiskBytes(o.TempRoot)
	if err != nil {
		return err
	}
	if free < o.MinFreeBytes || free-o.MinFreeBytes < o.WorkspaceBytes {
		return fmt.Errorf("media temporary disk has insufficient space")
	}
	return nil
}
