package worker

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v2/log"
)

type emptyLeaseRepo struct{ leaseFake }

func (*emptyLeaseRepo) ListMediaLeaseOwners(context.Context) ([]int32, error) { return nil, nil }

func TestV2WorkerSignalsInitializationWithEmptyQueue(t *testing.T) {
	w, _, objects := v2Fixture(t)
	w.Jobs = &emptyLeaseRepo{}
	var output bytes.Buffer
	w.Logger = log.NewStdLogger(&output)
	if err := w.Run(context.Background(), "empty-worker", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "worker_initialized") {
		t.Fatal("empty queue must still report successful initialization")
	}
	if objects.gets != 0 {
		t.Fatal("initialization must not require processing an object")
	}
}

func TestV2WorkerDoesNotSignalInitializationWhenTempRootIsLocked(t *testing.T) {
	w, _, _ := v2Fixture(t)
	lock, err := lockTempRoot(w.Options.TempRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	var output bytes.Buffer
	w.Logger = log.NewStdLogger(&output)
	if err := w.Run(context.Background(), "locked-worker", true); err == nil {
		t.Fatal("expected initialization failure")
	}
	if strings.Contains(output.String(), "worker_initialized") {
		t.Fatal("failed initialization must not be reported as ready")
	}
}

type leaseFake struct {
	job     *biz.MediaLease
	saves   int
	saveErr error
}

func (f *leaseFake) GetMediaLease(context.Context, int32, int32) (*biz.MediaLease, error) {
	return f.job, nil
}
func (f *leaseFake) ListMediaLeaseOwners(context.Context) ([]int32, error) { return []int32{7}, nil }
func (f *leaseFake) RecoverMediaLeases(context.Context, int32) error       { return nil }
func (f *leaseFake) HasActiveMediaLease(context.Context, int32, int32) (bool, error) {
	return false, nil
}
func (f *leaseFake) ResumePausedForRestore(context.Context, int32, int32, time.Time) error {
	return nil
}
func (f *leaseFake) AcquireMediaLease(context.Context, int32, string, time.Duration) (*biz.MediaLease, error) {
	if f.job.Status != "pending" {
		return nil, nil
	}
	f.job.Status = "running"
	f.job.Attempts++
	return f.job, nil
}
func (f *leaseFake) RenewMediaLease(context.Context, int32, int32, string, time.Duration) error {
	return nil
}
func (f *leaseFake) SetMediaLeaseResult(_ context.Context, _ int32, _ int32, _ string, key string) error {
	f.job.ResultKey = key
	return nil
}
func (f *leaseFake) CompleteMediaLease(context.Context, int32, int32, string, string, int64) error {
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	f.job.Status = "success"
	return nil
}
func (f *leaseFake) FailMediaLease(context.Context, int32, int32, string, string, bool) error {
	f.job.Status = "failed"
	return nil
}

type v2Store struct {
	workerStorageFake
	gets     int
	metadata map[string]map[string]string
}

func (f *v2Store) GetObject(ctx context.Context, key string) (io.ReadCloser, *storage.ObjectInfo, error) {
	f.gets++
	b := f.objects[key]
	return io.NopCloser(strings.NewReader(string(b))), &storage.ObjectInfo{SizeBytes: int64(len(b)), ETag: "source"}, nil
}
func (f *v2Store) HeadObject(ctx context.Context, key string) (*storage.ObjectInfo, error) {
	b, ok := f.objects[key]
	if !ok {
		return nil, nil
	}
	return &storage.ObjectInfo{SizeBytes: int64(len(b)), ETag: "source", ContentType: "image/jpeg", Metadata: f.metadata[key]}, nil
}
func (f *v2Store) PutDerivative(ctx context.Context, key string, r io.Reader, size int64, m map[string]string) (*storage.ObjectInfo, error) {
	f.metadata[key] = m
	return f.PutObject(ctx, key, r, size, "image/jpeg")
}

type coverFake struct{}

func (coverFake) ProcessCover(_ context.Context, _ string, output string) (string, error) {
	os.MkdirAll(output, 0700)
	p := filepath.Join(output, "thumbnail.jpg")
	f, e := os.Create(p)
	if e != nil {
		return "", e
	}
	e = jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 480, 480)), &jpeg.Options{Quality: 80})
	f.Close()
	return p, e
}
func v2Fixture(t *testing.T) (*MediaWorkerV2, *leaseFake, *v2Store) {
	t.Helper()
	jobs := &leaseFake{job: &biz.MediaLease{MediaProcessingJob: biz.MediaProcessingJob{ID: 1, MediaID: 2, Status: "pending", MaxAttempts: 3}, LeaseToken: "token"}}
	objects := &v2Store{workerStorageFake: workerStorageFake{objects: map[string][]byte{"prefix/accounts/7/events/1/u/original/a.jpg": []byte("source")}}, metadata: map[string]map[string]string{}}
	w := &MediaWorkerV2{Jobs: jobs, Medias: &workerMediaRepoFake{media: &biz.Media{ID: 2, OwnerID: 7, OriginalKey: "prefix/accounts/7/events/1/u/original/a.jpg", SizeBytes: 6, MediaType: "image"}}, Objects: objects, Images: coverFake{}, Videos: coverFake{}, Options: MediaV2Options{TempRoot: t.TempDir(), MinFreeBytes: 1, WorkspaceBytes: 1 << 20, MaxOriginalBytes: 1024, MaxCoverBytes: 100000, Retention: time.Hour, Lease: time.Minute, Heartbeat: time.Second, Timeout: 10 * time.Second}}
	return w, jobs, objects
}
func TestV2WorkerDownloadsOnceAndCleans(t *testing.T) {
	w, jobs, objects := v2Fixture(t)
	if err := w.RunOnce(context.Background(), "worker"); err != nil {
		t.Fatal(err)
	}
	if objects.gets != 1 || jobs.job.Status != "success" {
		t.Fatalf("gets=%d job=%+v", objects.gets, jobs.job)
	}
	entries, _ := os.ReadDir(w.Options.TempRoot)
	if len(entries) != 0 {
		t.Fatalf("leaked dirs: %v", entries)
	}
}
func TestV2WorkerSaveFailureDoesNotDownloadAgain(t *testing.T) {
	w, jobs, objects := v2Fixture(t)
	jobs.saveErr = errors.New("database unavailable")
	if err := w.RunOnce(context.Background(), "worker"); err == nil {
		t.Fatal("expected save failure")
	}
	if objects.gets != 1 {
		t.Fatalf("downloads=%d", objects.gets)
	}
	if jobs.job.Status != "running" {
		t.Fatal("must not confuse write failure with process failure")
	}
}

func TestV2WorkerReusesUploadedCoverBeforeOriginalGet(t *testing.T) {
	w, jobs, objects := v2Fixture(t)
	original := w.Medias.(*workerMediaRepoFake).media
	key := "prefix/accounts/7/events/1/u/derived/v2/previous/thumbnail.jpg"
	jobs.job.ResultKey = key
	objects.objects[key] = []byte("cover")
	objects.metadata[key] = sourceMetadata(original, &storage.ObjectInfo{SizeBytes: 6, ETag: "source"})
	if err := w.RunOnce(context.Background(), "worker"); err != nil {
		t.Fatal(err)
	}
	if objects.gets != 0 || jobs.job.Status != "success" {
		t.Fatalf("downloads=%d status=%s", objects.gets, jobs.job.Status)
	}
}
func TestV2WorkerLowDiskDoesNotClaim(t *testing.T) {
	w, jobs, objects := v2Fixture(t)
	w.Options.MinFreeBytes = 1 << 62
	if err := w.RunOnce(context.Background(), "worker"); err != nil {
		t.Fatal(err)
	}
	if jobs.job.Attempts != 0 || objects.gets != 0 {
		t.Fatal("low disk consumed work")
	}
}
