package cos

import (
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"lifevault-service/internal/conf"
	httpErrors "lifevault-service/internal/errors"
	"lifevault-service/internal/storage"

	"github.com/go-kratos/kratos/v2/log"
	qcos "github.com/tencentyun/cos-go-sdk-v5"
	sts "github.com/tencentyun/qcloud-cos-sts-sdk/go"
	"google.golang.org/protobuf/types/known/durationpb"
)

type federationFake struct {
	options *sts.CredentialOptions
	result  *sts.CredentialResult
	err     error
}

type captureLogger struct {
	keyvals []any
}

func (l *captureLogger) Log(_ log.Level, keyvals ...any) error {
	l.keyvals = append([]any(nil), keyvals...)
	return nil
}

func (f *federationFake) GetCredential(options *sts.CredentialOptions) (*sts.CredentialResult, error) {
	f.options = options
	return f.result, f.err
}

func TestBuildFederationTokenPolicyIsObjectScoped(t *testing.T) {
	backend := &COSStorage{
		config: &conf.Storage_COS{SecretId: "id", SecretKey: "key", Region: "ap-shanghai", Bucket: "vault-123456", AppId: "123456", ObjectPrefix: "lifevault/test"},
		federation: &federationFake{result: &sts.CredentialResult{
			ExpiredTime: int(time.Now().Add(15 * time.Minute).Unix()),
			Credentials: &sts.Credentials{TmpSecretID: "tmp-id", TmpSecretKey: "tmp-key", SessionToken: "session-token"},
		}},
	}

	grant, err := backend.IssueUploadGrant(context.Background(), "lifevault/test/accounts/1/events/2/u/original/photo.jpg", 12, "image/jpeg", 15*time.Minute)
	if err != nil {
		t.Fatalf("IssueUploadGrant() error = %v", err)
	}
	fake := backend.federation.(*federationFake)
	if fake.options == nil || fake.options.Policy == nil || len(fake.options.Policy.Statement) != 1 {
		t.Fatal("federation policy was not sent")
	}
	statement := fake.options.Policy.Statement[0]
	if strings.Join(statement.Action, ",") != "name/cos:PutObject,name/cos:InitiateMultipartUpload,name/cos:ListParts,name/cos:UploadPart,name/cos:CompleteMultipartUpload" {
		t.Fatalf("policy actions = %#v, want object-scoped put/init/list-parts/upload-part/complete", statement.Action)
	}
	wantResource := "qcs::cos:ap-shanghai:uid/123456:vault-123456/lifevault/test/accounts/1/events/2/u/original/photo.jpg"
	if len(statement.Resource) != 1 || statement.Resource[0] != wantResource {
		t.Fatalf("policy resource = %#v, want %#v", statement.Resource, wantResource)
	}
	if grant.TemporarySecretID != "tmp-id" || grant.TemporarySecretKey != "tmp-key" || grant.SessionToken != "session-token" {
		t.Fatal("temporary credential fields were not copied")
	}
	if grant.ExpiredAt.After(time.Now().UTC().Add(15 * time.Minute)) {
		t.Fatal("grant expiration exceeds requested ttl")
	}
}

func TestIssueUploadGrantRejectsUnsafeInputsAndLongTTL(t *testing.T) {
	fake := &federationFake{result: &sts.CredentialResult{ExpiredTime: int(time.Now().Add(time.Hour).Unix()), Credentials: &sts.Credentials{TmpSecretID: "id", TmpSecretKey: "key", SessionToken: "token"}}}
	backend := &COSStorage{config: &conf.Storage_COS{Region: "ap-shanghai", Bucket: "vault-123456", AppId: "123456"}, federation: fake}
	cases := []struct {
		name string
		key  string
		ttl  time.Duration
	}{
		{name: "empty key", key: "", ttl: 15 * time.Minute},
		{name: "traversal", key: "lifevault/../escape", ttl: 15 * time.Minute},
		{name: "leading slash", key: "/escape", ttl: 15 * time.Minute},
		{name: "too short", key: "lifevault/object", ttl: time.Minute},
		{name: "too long", key: "lifevault/object", ttl: 2 * time.Hour},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := backend.IssueUploadGrant(context.Background(), tc.key, 1, "image/jpeg", tc.ttl); err == nil {
				t.Fatal("IssueUploadGrant() error = nil")
			}
		})
	}
	if fake.options != nil {
		t.Fatal("federation client called for invalid input")
	}
}

func TestTranslateErrorHidesSDKDetails(t *testing.T) {
	raw := stderrors.New("secret-key=must-not-leak https://bucket.example/signature")
	err := translateError("head_object", raw)
	if strings.Contains(err.Error(), "must-not-leak") || strings.Contains(err.Error(), "signature") {
		t.Fatalf("translated error leaked SDK detail: %v", err)
	}
	if got := httpErrors.FromError(err); got.Code != httpErrors.ErrDependencyUnavailable.Code {
		t.Fatalf("translated code = %d, want %d", got.Code, httpErrors.ErrDependencyUnavailable.Code)
	}
}

func TestObjectInfoFromHTTP(t *testing.T) {
	response := &http.Response{
		ContentLength: 42,
		Header:        make(http.Header),
	}
	response.Header.Set("Content-Type", "image/jpeg")
	response.Header.Set("ETag", "\"etag\"")
	response.Header.Set("Last-Modified", "Wed, 21 Oct 2015 07:28:00 GMT")
	response.Header.Set("X-Cos-Meta-Sha", "abc")
	response.Header.Set("X-Cos-Request-Id", "request-id")
	got := objectInfoFromHTTP("lifevault/object", response)
	if got.ObjectKey != "lifevault/object" || got.SizeBytes != 42 || got.ContentType != "image/jpeg" || got.ETag != "\"etag\"" {
		t.Fatalf("object info = %#v", got)
	}
	if got.Metadata["sha"] != "abc" || got.LastModified.IsZero() {
		t.Fatalf("object info metadata/time = %#v", got)
	}
}

func TestNewCOSStorageRejectsInvalidConfigWithoutSecret(t *testing.T) {
	secret := "do-not-leak"
	_, _, err := NewCOSStorage(&conf.Storage{Cos: &conf.Storage_COS{SecretId: secret}}, log.NewStdLogger(io.Discard))
	if err == nil {
		t.Fatal("NewCOSStorage() error = nil")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("configuration error leaked secret: %v", err)
	}
}

func TestSDKErrorLogsOnlySafeContext(t *testing.T) {
	logger := &captureLogger{}
	backend := &COSStorage{log: log.NewHelper(logger)}
	objectKey := "lifevault/accounts/1/events/2/original/secret.jpg"
	secretKey := "secret-key=must-not-leak"
	sessionToken := "session-token=must-not-leak"
	signedURL := "https://bucket.example/object?sign=must-not-leak"
	response := &http.Response{Header: http.Header{"X-Cos-Request-Id": []string{"request-123"}}}
	raw := &qcos.ErrorResponse{RequestID: "request-123", Message: secretKey + " " + sessionToken + " " + signedURL}

	if err := backend.sdkError("head_object", objectKey, raw, response); err == nil {
		t.Fatal("sdkError() error = nil")
	}

	logText := strings.Join(strings.Fields(fmt.Sprint(logger.keyvals)), " ")
	if !strings.Contains(logText, "object_hash") || !strings.Contains(logText, objectHash(objectKey)) {
		t.Fatalf("safe object context missing from log: %q", logText)
	}
	if !strings.Contains(logText, "request_id") || !strings.Contains(logText, "request-123") {
		t.Fatalf("request id missing from log: %q", logText)
	}
	for _, forbidden := range []string{objectKey, secretKey, sessionToken, signedURL} {
		if strings.Contains(logText, forbidden) {
			t.Fatalf("log leaked sensitive value %q: %q", forbidden, logText)
		}
	}
}

func TestCOSIntegration(t *testing.T) {
	if os.Getenv("TEST_COS") != "1" {
		t.Skip("set TEST_COS=1 to run the real Tencent Cloud COS integration test")
	}
	required := []string{"COS_SECRET_ID", "COS_SECRET_KEY", "COS_REGION", "COS_BUCKET", "COS_APP_ID", "COS_OBJECT_PREFIX", "COS_UPLOAD_TTL", "COS_URL_TTL"}
	missing := make([]string, 0)
	for _, name := range required {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Skipf("real COS integration requires environment variables: %s", strings.Join(missing, ", "))
	}
	uploadTTL, err := time.ParseDuration(os.Getenv("COS_UPLOAD_TTL"))
	if err != nil {
		t.Skip("COS_UPLOAD_TTL must be a valid Go duration")
	}
	urlTTL, err := time.ParseDuration(os.Getenv("COS_URL_TTL"))
	if err != nil {
		t.Skip("COS_URL_TTL must be a valid Go duration")
	}
	if uploadTTL < minUploadGrantTTL {
		t.Skip("COS_UPLOAD_TTL must be at least 15m for STS federation credentials")
	}
	cfg := &conf.Storage{Cos: &conf.Storage_COS{
		SecretId: os.Getenv("COS_SECRET_ID"), SecretKey: os.Getenv("COS_SECRET_KEY"), Region: os.Getenv("COS_REGION"), Bucket: os.Getenv("COS_BUCKET"), AppId: os.Getenv("COS_APP_ID"), ObjectPrefix: os.Getenv("COS_OBJECT_PREFIX"), UploadTtl: durationpb.New(uploadTTL), UrlTtl: durationpb.New(urlTTL),
	}}
	backend, cleanup, err := NewCOSStorage(cfg, log.NewStdLogger(io.Discard))
	if err != nil {
		t.Fatal("creating COS client failed")
	}
	defer cleanup()
	key := storage.BuildObjectKey("lifevault-test", uint64(time.Now().UnixNano()), 1, "integration", "object.txt")
	grant, err := backend.IssueUploadGrant(context.Background(), key, int64(len("lifevault integration")), "text/plain", uploadTTL)
	if err != nil {
		t.Fatal("issuing upload grant failed")
	}
	u, err := qcos.NewBucketURL(grant.Bucket, grant.Region, true)
	if err != nil {
		t.Fatal("building COS URL failed")
	}
	tmpClient := qcos.NewClient(&qcos.BaseURL{BucketURL: u}, &http.Client{Transport: &qcos.AuthorizationTransport{SecretID: grant.TemporarySecretID, SecretKey: grant.TemporarySecretKey, SessionToken: grant.SessionToken}, Timeout: 30 * time.Second})
	if _, err := tmpClient.Object.Put(context.Background(), grant.ObjectKey, strings.NewReader("lifevault integration"), &qcos.ObjectPutOptions{ObjectPutHeaderOptions: &qcos.ObjectPutHeaderOptions{ContentLength: int64(len("lifevault integration")), ContentType: "text/plain"}}); err != nil {
		t.Fatal("uploading integration object failed")
	}
	defer backend.DeleteObject(context.Background(), key)
	info, err := backend.HeadObject(context.Background(), key)
	if err != nil || info == nil || info.SizeBytes != int64(len("lifevault integration")) {
		t.Fatal("head integration object failed")
	}
	presigned, err := backend.PresignGet(context.Background(), key, urlTTL)
	if err != nil || presigned == nil {
		t.Fatal("presigning integration object failed")
	}
	getResponse, err := (&http.Client{Timeout: 30 * time.Second}).Get(presigned.URL)
	if err != nil {
		t.Fatal("reading integration object failed")
	}
	defer getResponse.Body.Close()
	body, err := io.ReadAll(getResponse.Body)
	if err != nil || string(body) != "lifevault integration" {
		t.Fatal("integration object content mismatch")
	}
	if err := backend.DeleteObject(context.Background(), key); err != nil {
		t.Fatal("deleting integration object failed")
	}
}
