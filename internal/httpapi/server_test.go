package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rate-limiter/internal/limiter"
)

func newTestServer() *Server {
	return NewServer(limiter.NewService())
}

func TestHealthz(t *testing.T) {
	srv := httptest.NewServer(newTestServer().Routes())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestCheckAllowedDecision(t *testing.T) {
	srv := httptest.NewServer(newTestServer().Routes())
	defer srv.Close()

	body := `{"key":"user-1","algorithm":"token_bucket","limit":5,"window_ms":1000,"burst":5}`
	resp, err := http.Post(srv.URL+"/check", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /check: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var decision checkResponse
	if err := json.NewDecoder(resp.Body).Decode(&decision); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !decision.Allowed {
		t.Fatal("expected first request to be allowed")
	}
	if decision.Remaining != 4 {
		t.Fatalf("expected remaining=4, got %d", decision.Remaining)
	}
	if decision.Algorithm != limiter.TokenBucket || decision.Limit != 5 {
		t.Fatalf("unexpected decision metadata: %+v", decision)
	}
	if got := resp.Header.Get("X-RateLimit-Limit"); got != "5" {
		t.Fatalf("X-RateLimit-Limit = %q, want 5", got)
	}
	if got := resp.Header.Get("X-RateLimit-Remaining"); got != "4" {
		t.Fatalf("X-RateLimit-Remaining = %q, want 4", got)
	}
}

func TestCheckRejectsBadRequests(t *testing.T) {
	srv := httptest.NewServer(newTestServer().Routes())
	defer srv.Close()

	cases := []struct {
		name string
		body string
	}{
		{"invalid JSON", `not-json`},
		{"missing key", `{"algorithm":"fixed_window","limit":5,"window_ms":1000}`},
		{"unsupported algorithm", `{"key":"k","algorithm":"nope","limit":5,"window_ms":1000}`},
		{"non-positive limit", `{"key":"k","algorithm":"fixed_window","limit":0,"window_ms":1000}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Post(srv.URL+"/check", "application/json", strings.NewReader(tc.body))
			if err != nil {
				t.Fatalf("POST /check: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", resp.StatusCode)
			}
		})
	}
}

func TestCheckFromQuery(t *testing.T) {
	srv := httptest.NewServer(newTestServer().Routes())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/check?key=q1&algorithm=fixed_window&limit=2&window_ms=60000")
	if err != nil {
		t.Fatalf("GET /check: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var decision checkResponse
	if err := json.NewDecoder(resp.Body).Decode(&decision); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !decision.Allowed || decision.Remaining != 1 {
		t.Fatalf("unexpected decision: %+v", decision)
	}
}

func TestLimitedAllowsThenDenies(t *testing.T) {
	srv := httptest.NewServer(newTestServer().Routes())
	defer srv.Close()

	url := srv.URL + "/limited?key=demo&algorithm=fixed_window&limit=2&window_ms=60000"

	for i := 0; i < 2; i++ {
		resp, err := http.Get(url)
		if err != nil {
			t.Fatalf("GET /limited #%d: %v", i+1, err)
		}
		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, resp.StatusCode)
		}
	}

	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET /limited #3: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Retry-After"); got == "" {
		t.Fatal("expected Retry-After header on 429")
	}
	if got := resp.Header.Get("X-RateLimit-Remaining"); got != "0" {
		t.Fatalf("X-RateLimit-Remaining = %q, want 0", got)
	}
}

func TestLimitedRejectsInvalidQuery(t *testing.T) {
	srv := httptest.NewServer(newTestServer().Routes())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/limited?limit=abc")
	if err != nil {
		t.Fatalf("GET /limited: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestHomePageServesHTML(t *testing.T) {
	srv := httptest.NewServer(newTestServer().Routes())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", ct)
	}
}
