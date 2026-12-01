package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/error":
			w.WriteHeader(http.StatusInternalServerError)
		case "/slow":
			select {
			case <-time.After(4 * time.Second):
				w.WriteHeader(http.StatusOK)
			case <-r.Context().Done():
			}
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	tests := []struct {
		name         string
		url          string
		wantStatus   int
		wantErr      bool
		wantDeadline bool
	}{
		{
			name:       "successful HTTP request",
			url:        server.URL + "/ok",
			wantStatus: http.StatusOK,
		},
		{
			name:       "HTTP error status is reachable",
			url:        server.URL + "/error",
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:    "invalid URL",
			url:     "://invalid-url",
			wantErr: true,
		},
		{
			name:         "request timeout",
			url:          server.URL + "/slow",
			wantErr:      true,
			wantDeadline: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Check(context.Background(), tt.url)

			if result.URL != tt.url {
				t.Errorf("Result.URL = %q, want %q", result.URL, tt.url)
			}
			if result.Status != tt.wantStatus {
				t.Errorf("Result.Status = %d, want %d", result.Status, tt.wantStatus)
			}
			if result.Duration < 0 {
				t.Errorf("Result.Duration = %v, want non-negative duration", result.Duration)
			}
			if (result.Err != nil) != tt.wantErr {
				t.Errorf("Result.Err = %v, want error presence %t", result.Err, tt.wantErr)
			}
			if got := errors.Is(result.Err, context.DeadlineExceeded); got != tt.wantDeadline {
				t.Errorf("errors.Is(Result.Err, context.DeadlineExceeded) = %t, want %t", got, tt.wantDeadline)
			}
		})
	}
}

func TestCheckURLs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/error" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	tests := []struct {
		name string
		urls []string
	}{
		{
			name: "multiple URLs are all checked",
			urls: []string{
				server.URL + "/one",
				server.URL + "/two",
				server.URL + "/error",
				server.URL + "/four",
				server.URL + "/five",
				server.URL + "/six",
			},
		},
		{
			name: "empty URL list",
			urls: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := CheckURLs(context.Background(), tt.urls, 3)

			if len(results) != len(tt.urls) {
				t.Fatalf("got %d results, want %d", len(results), len(tt.urls))
			}

			remaining := make(map[string]int, len(tt.urls))
			for _, url := range tt.urls {
				remaining[url]++
			}
			for _, result := range results {
				if remaining[result.URL] == 0 {
					t.Errorf("unexpected or duplicate result URL %q", result.URL)
					continue
				}
				remaining[result.URL]--
			}
			for url, count := range remaining {
				if count != 0 {
					t.Errorf("URL %q returned %d fewer times than expected", url, count)
				}
			}
		})
	}
}

func BenchmarkCheckURLs(b *testing.B) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	urls := []string{
		server.URL + "/one",
		server.URL + "/two",
		server.URL + "/three",
		server.URL + "/four",
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		results := CheckURLs(context.Background(), urls, 4)
		if len(results) != len(urls) {
			b.Fatalf("got %d results, want %d", len(results), len(urls))
		}
	}
}
