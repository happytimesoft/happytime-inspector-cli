package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/status" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"0.1.0","edition":"free","apiVersion":1,"sdk":true,"links":{"website":"https://example.test"}}`))
	}))
	defer server.Close()

	client := New(server.URL)
	status, err := client.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Edition != "free" || status.APIVersion != 1 {
		t.Fatalf("unexpected status: %+v", status)
	}
	if status.Links["website"] != "https://example.test" {
		t.Fatalf("missing links: %+v", status.Links)
	}
}

func TestScan(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/scan" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"schema":"htinspector.scan/v1","count":0,"devices":[]}`))
	}))
	defer server.Close()

	client := New(server.URL)
	raw, err := client.Scan(context.Background(), ScanRequest{Timeout: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Fatal("empty scan response")
	}
}
