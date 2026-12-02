package cos

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func TestIdleDownloadCancelsStalledRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	body := newIdleReadCloser(io.NopCloser(strings.NewReader("a")), cancel, 20*time.Millisecond)
	defer body.Close()
	buf := make([]byte, 1)
	if n, err := body.Read(buf); n != 1 || err != nil {
		t.Fatalf("read=%d err=%v", n, err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("idle body did not cancel request")
	}
}
