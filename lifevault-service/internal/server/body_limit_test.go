package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestBodyLimitRejectsStreamingOversizeBeforeHandler(t *testing.T) {
	called := false
	handler := requestBodyLimitFilter(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	req := httptest.NewRequest(http.MethodPost, "/v1/user/media", io.NopCloser(strings.NewReader(strings.Repeat("x", int(maxJSONBodyBytes)+1))))
	req.ContentLength = -1
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusRequestEntityTooLarge || called {
		t.Fatalf("status=%d handler called=%v", response.Code, called)
	}
}

func TestRequestBodyLimitPreservesValidBody(t *testing.T) {
	handler := requestBodyLimitFilter(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != `{"ok":true}` {
			t.Errorf("body=%q err=%v", body, err)
		}
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"ok":true}`)))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d", response.Code)
	}
}
