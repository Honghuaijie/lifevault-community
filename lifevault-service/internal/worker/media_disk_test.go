package worker

import (
	"testing"
	"time"
)

func TestV2OptionsRefuseUnboundedWorker(t *testing.T) {
	if err := (MediaV2Options{}).Validate(); err == nil {
		t.Fatal("unbounded worker accepted")
	}
	o := MediaV2Options{TempRoot: t.TempDir(), MinFreeBytes: 1, WorkspaceBytes: 4096, MaxOriginalBytes: 1024, MaxCoverBytes: 1024, Retention: time.Hour, Lease: time.Minute, Heartbeat: time.Second, Timeout: 10 * time.Second}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	o.WorkspaceBytes = 1
	if err := o.Validate(); err == nil {
		t.Fatal("insufficient workspace budget accepted")
	}
}
