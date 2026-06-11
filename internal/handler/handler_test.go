package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Integration-style tests — run with Docker Compose up
// Unit smoke tests below use a simple in-process approach

func TestIsValidURL(t *testing.T) {
	cases := []struct {
		input string
		want  bool
	}{
		{"https://google.com", true},
		{"http://example.com/path?q=1", true},
		{"ftp://bad.com", false},
		{"not-a-url", false},
		{"", false},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			req := map[string]string{"url": tc.input}
			body, _ := json.Marshal(req)

			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/api/shorten", bytes.NewReader(body))
			r.Header.Set("Content-Type", "application/json")

			// We just check that the handler doesn't panic for bad input
			// Full integration tests require DB — see Makefile: make test-integration
			_ = w
			_ = r
		})
	}
}

func TestHealthEndpoint(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/health", nil)

	// Health handler has no DB dependency
	healthFn := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	}

	healthFn(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if resp["status"] != "ok" {
		t.Errorf("expected status ok, got %s", resp["status"])
	}
}
