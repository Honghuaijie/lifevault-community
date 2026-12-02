package service

// This test intentionally talks to a running API and a real private COS
// bucket. It never reads configs/.env and is skipped unless TEST_E2E=1.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	qcos "github.com/tencentyun/cos-go-sdk-v5"
)

func TestMediaE2E(t *testing.T) {
	client, baseURL, eventID := newMediaE2EClient(t)
	runMediaE2EFlow(t, client, baseURL, eventID, "image", "e2e.jpg", "image/jpeg", e2EJPEG(t, time.Now().UTC().UnixNano()), []string{"original", "preview", "thumbnail"})
}

func TestMediaVideoE2E(t *testing.T) {
	client, baseURL, eventID := newMediaE2EClient(t)
	content := e2EVideo(t)
	runMediaE2EFlow(t, client, baseURL, eventID, "video", "e2e.mp4", "video/mp4", content, []string{"original", "preview", "cover"})
}

func newMediaE2EClient(t *testing.T) (*http.Client, string, int) {
	t.Helper()
	if os.Getenv("TEST_E2E") != "1" {
		t.Skip("set TEST_E2E=1 to run the real API/COS media flow")
	}
	required := []string{"TEST_E2E_BASE_URL", "TEST_E2E_USERNAME", "TEST_E2E_PASSWORD", "TEST_E2E_EVENT_ID", "COS_SECRET_ID", "COS_SECRET_KEY", "COS_REGION", "COS_BUCKET", "COS_APP_ID"}
	missing := make([]string, 0)
	for _, name := range required {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Skipf("media E2E requires environment variables: %s", strings.Join(missing, ", "))
	}

	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TEST_E2E_BASE_URL")), "/")
	eventID, err := strconv.Atoi(os.Getenv("TEST_E2E_EVENT_ID"))
	if err != nil || eventID <= 0 {
		t.Fatal("TEST_E2E_EVENT_ID must be a positive integer")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal("create cookie jar")
	}
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	postE2EJSON(t, client, baseURL+"/v1/public/auth/login", map[string]any{"username": os.Getenv("TEST_E2E_USERNAME"), "password": os.Getenv("TEST_E2E_PASSWORD")}, http.StatusOK)
	return client, baseURL, eventID
}

func runMediaE2EFlow(t *testing.T, client *http.Client, baseURL string, eventID int, expectedMediaType, extension, mimeType string, content []byte, usages []string) {
	t.Helper()
	runID := strconv.FormatInt(time.Now().UTC().UnixNano(), 10)
	digest := sha256.New()
	_, _ = fmt.Fprintf(digest, "lifevault-media-fingerprint-v1\x00%d\x00", len(content))
	_, _ = digest.Write(content)
	fingerprint := hex.EncodeToString(digest.Sum(nil))
	prepare := postE2EJSON(t, client, baseURL+"/v1/user/media/prepareUpload", map[string]any{
		"event_id": eventID, "original_name": "e2e-" + runID + extension, "mime_type": mimeType, "size_bytes": len(content), "fingerprint": fingerprint,
	}, http.StatusOK)
	data := e2EMap(t, prepare, "data")
	uploadID := e2EString(t, data, "uploadId", "upload_id")
	objectKey := e2EString(t, data, "objectKey", "object_key")
	credential := e2EMap(t, data, "credential")
	tmpID := e2EString(t, credential, "temporarySecretId", "temporary_secret_id")
	tmpKey := e2EString(t, credential, "temporarySecretKey", "temporary_secret_key")
	token := e2EString(t, credential, "sessionToken", "session_token")
	region := e2EString(t, credential, "region")
	bucket := e2EString(t, credential, "bucket")
	bucketURL, err := qcos.NewBucketURL(bucket, region, true)
	if err != nil {
		t.Fatal("build COS endpoint")
	}
	uploader := qcos.NewClient(&qcos.BaseURL{BucketURL: bucketURL}, &http.Client{Transport: &qcos.AuthorizationTransport{SecretID: tmpID, SecretKey: tmpKey, SessionToken: token}, Timeout: 30 * time.Second})
	if _, err := uploader.Object.Put(context.Background(), objectKey, bytes.NewReader(content), &qcos.ObjectPutOptions{ObjectPutHeaderOptions: &qcos.ObjectPutHeaderOptions{ContentLength: int64(len(content)), ContentType: mimeType}}); err != nil {
		t.Fatal("upload object")
	}
	defer func() { _, _ = uploader.Object.Delete(context.Background(), objectKey) }()

	confirmed := postE2EJSON(t, client, baseURL+"/v1/user/media/confirmUpload", map[string]any{"upload_id": uploadID}, http.StatusOK)
	media := e2EMap(t, e2EMap(t, confirmed, "data"), "media")
	mediaID := int(e2ENumber(t, media, "id"))
	if mediaID <= 0 {
		t.Fatal("confirm response did not contain media id")
	}
	if got := e2EString(t, media, "mediaType", "media_type"); got != expectedMediaType {
		t.Fatalf("media type=%q want=%q", got, expectedMediaType)
	}
	waitE2EMediaReady(t, client, baseURL, mediaID)
	for _, usage := range usages {
		urlReply := postE2EJSON(t, client, baseURL+"/v1/user/media/createUrl", map[string]any{"id": mediaID, "usage": usage}, http.StatusOK)
		urlData := e2EMap(t, urlReply, "data")
		expectedContentType := ""
		if usage == "original" {
			expectedContentType = mimeType
		}
		verifyE2EURL(t, e2EString(t, urlData, "url"), expectedContentType)
	}
	postE2EJSON(t, client, baseURL+"/v1/user/media/delete", map[string]any{"id": mediaID}, http.StatusOK)
	getE2EJSON(t, client, baseURL+"/v1/user/media/deletedList?event_id="+strconv.Itoa(eventID), http.StatusOK)
	postE2EJSON(t, client, baseURL+"/v1/user/media/restore", map[string]any{"id": mediaID}, http.StatusOK)
	postE2EJSON(t, client, baseURL+"/v1/user/media/delete", map[string]any{"id": mediaID}, http.StatusOK)
	postE2EJSON(t, client, baseURL+"/v1/user/media/permanentlyDelete", map[string]any{"id": mediaID}, http.StatusOK)
	getE2EJSON(t, client, fmt.Sprintf("%s/v1/user/media/get/%d", baseURL, mediaID), http.StatusNotFound)
	if _, err := uploader.Object.Head(context.Background(), objectKey, nil); err == nil {
		t.Fatal("COS original object still exists after permanent delete")
	}
}

func e2EVideo(t *testing.T) []byte {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	baseDir := t.TempDir()
	path := filepath.Join(baseDir, "input.mp4")
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=320x180:rate=24", "-t", "1.5", "-an", "-pix_fmt", "yuv420p", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create E2E video failed: %v (%s)", err, strings.TrimSpace(string(output)))
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read E2E video: %v", err)
	}
	return content
}

func waitE2EMediaReady(t *testing.T, client *http.Client, baseURL string, mediaID int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		reply := getE2EJSON(t, client, fmt.Sprintf("%s/v1/user/media/get/%d", baseURL, mediaID), http.StatusOK)
		data := e2EMap(t, reply, "data")
		media := e2EMap(t, data, "media")
		status := e2EString(t, media, "processingStatus", "processing_status")
		switch status {
		case "ready":
			return
		case "failed":
			t.Fatalf("media E2E worker reported failed processing")
		}
		if time.Now().After(deadline) {
			t.Fatalf("media E2E worker did not reach ready state before timeout")
		}
		time.Sleep(2 * time.Second)
	}
}

func verifyE2EURL(t *testing.T, endpoint, expectedContentType string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, endpoint, nil)
	if err != nil {
		t.Fatal("build signed URL request")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal("signed URL request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("signed URL status=%d want=%d", resp.StatusCode, http.StatusOK)
	}
	if expectedContentType != "" && !strings.EqualFold(resp.Header.Get("Content-Type"), expectedContentType) {
		t.Fatalf("signed URL content type=%q want=%q", resp.Header.Get("Content-Type"), expectedContentType)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatal("read signed URL response")
	}
}

func e2EJPEG(t *testing.T, seed int64) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 20), G: uint8(y * 20), B: uint8(seed%255 + int64(x+y)%255), A: 255})
		}
	}
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func postE2EJSON(t *testing.T, client *http.Client, endpoint string, payload any, wantStatus int) map[string]any {
	return e2EJSON(t, client, http.MethodPost, endpoint, payload, wantStatus)
}

func getE2EJSON(t *testing.T, client *http.Client, endpoint string, wantStatus int) map[string]any {
	return e2EJSON(t, client, http.MethodGet, endpoint, nil, wantStatus)
}

func e2EJSON(t *testing.T, client *http.Client, method, endpoint string, payload any, wantStatus int) map[string]any {
	t.Helper()
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, endpoint, body)
	if err != nil {
		t.Fatal("build E2E request")
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal("E2E request failed")
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal("read E2E response")
	}
	if resp.StatusCode != wantStatus {
		t.Fatalf("E2E %s status=%d want=%d body=%s", endpoint, resp.StatusCode, wantStatus, strings.TrimSpace(string(responseBody)))
	}
	var decoded map[string]any
	if err := json.Unmarshal(responseBody, &decoded); err != nil {
		t.Fatal("decode E2E response")
	}
	return decoded
}

func e2EMap(t *testing.T, source map[string]any, keys ...string) map[string]any {
	t.Helper()
	for _, key := range keys {
		if value, ok := source[key].(map[string]any); ok {
			return value
		}
	}
	t.Fatal(fmt.Sprintf("E2E response missing object %v", keys))
	return nil
}

func e2EString(t *testing.T, source map[string]any, keys ...string) string {
	t.Helper()
	for _, key := range keys {
		if value, ok := source[key].(string); ok && value != "" {
			return value
		}
	}
	t.Fatal(fmt.Sprintf("E2E response missing string %v", keys))
	return ""
}

func e2ENumber(t *testing.T, source map[string]any, key string) float64 {
	t.Helper()
	if value, ok := source[key].(float64); ok {
		return value
	}
	t.Fatal(fmt.Sprintf("E2E response missing number %s", key))
	return 0
}
