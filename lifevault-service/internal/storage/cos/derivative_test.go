package cos

import (
	"context"
	qcos "github.com/tencentyun/cos-go-sdk-v5"
	"google.golang.org/protobuf/types/known/durationpb"
	"io"
	"lifevault-service/internal/conf"
	"net/http"
	"strings"
	"testing"
	"time"
)

type derivativeTransport func(*http.Request) (*http.Response, error)

func (f derivativeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDerivativePutUsesStandardAndSourceMetadata(t *testing.T) {
	object, closeFn, err := NewCOSStorage(&conf.Storage{Cos: &conf.Storage_COS{SecretId: "id", SecretKey: "key", Region: "ap-shanghai", Bucket: "vault-123456", AppId: "123456", ObjectPrefix: "lifevault/test", UploadTtl: durationpb.New(time.Minute), UrlTtl: durationpb.New(time.Minute)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	s := object.(*COSStorage)
	s.client = qcos.NewClient(s.client.BaseURL, &http.Client{Transport: derivativeTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("X-Cos-Storage-Class") != "STANDARD" || r.Header.Get("X-Cos-Meta-Source-Etag") != "source" {
			t.Errorf("missing derivative headers: %v", r.Header)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})})
	_, err = s.PutDerivative(context.Background(), "lifevault/test/derived/cover.jpg", strings.NewReader("jpeg"), 4, map[string]string{"source-etag": "source"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWorkerCOSGetDoesNotRetryWholeObject(t *testing.T) {
	object, closeFn, err := NewCOSStorage(&conf.Storage{Cos: &conf.Storage_COS{SecretId: "id", SecretKey: "key", Region: "ap-shanghai", Bucket: "vault-123456", AppId: "123456", ObjectPrefix: "lifevault/test", UploadTtl: durationpb.New(time.Minute), UrlTtl: durationpb.New(time.Minute)}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	s := object.(*COSStorage)
	configuration := s.downloadClient.Conf
	calls := 0
	s.downloadClient = qcos.NewClient(s.downloadClient.BaseURL, &http.Client{Transport: derivativeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("<Error><Code>ServiceUnavailable</Code></Error>"))}, nil
	})})
	s.downloadClient.Conf = configuration
	_, _, err = s.GetObject(context.Background(), "lifevault/test/original/video.mp4")
	if err == nil || calls != 1 {
		t.Fatalf("get error=%v attempts=%d", err, calls)
	}
}
