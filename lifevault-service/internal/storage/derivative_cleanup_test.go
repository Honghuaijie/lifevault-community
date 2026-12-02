package storage

import (
	"context"
	"testing"
	"time"
)

type cleanupFake struct {
	ObjectStorage
	deleted []string
}

func (f *cleanupFake) ListDerivatives(context.Context, string, string) ([]ObjectInfo, string, error) {
	return []ObjectInfo{{ObjectKey: "p/u/derived/v2/a/cover.jpg", LastModified: time.Now()}}, "", nil
}
func (f *cleanupFake) DeleteObject(_ context.Context, key string) error {
	f.deleted = append(f.deleted, key)
	return nil
}
func TestDeleteDerivativesUsesExactUploadPrefix(t *testing.T) {
	f := &cleanupFake{}
	if err := DeleteMediaDerivatives(context.Background(), f, "p/u/original/a.mp4"); err != nil {
		t.Fatal(err)
	}
	if len(f.deleted) != 1 || f.deleted[0] != "p/u/derived/v2/a/cover.jpg" {
		t.Fatalf("deleted: %v", f.deleted)
	}
}
