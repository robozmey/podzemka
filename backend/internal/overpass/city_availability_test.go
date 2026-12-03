package overpass

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBoundedMirrorsDoNotWaitForStalledServer(t *testing.T) {
	t.Setenv("OSM_CACHE_DIR", "")
	started := make(chan struct{})
	release := make(chan struct{})
	route := subwayRoute(90, "1", 1, 2)
	route.Tags["network"] = "City Metro"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(started)
			select {
			case <-r.Context().Done():
			case <-release:
			}
			return
		}
		select {
		case <-started:
		case <-r.Context().Done():
			return
		}
		_ = json.NewEncoder(w).Encode(response{Elements: []element{stationNode(1, "A", 37, "1980"), stationNode(2, "B", 37.01, "1980"), route}})
	}))
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	content, err := fetchBoundedMirrors(ctx, server.Client(), []string{server.URL + "/slow", server.URL + "/fast"}, cityArea{bounds: "54,36,56,38", names: []string{"City"}})
	if err != nil || len(content.Stations) != 2 {
		t.Fatalf("healthy mirror was blocked: stations=%d err=%v", len(content.Stations), err)
	}
}

func TestCityCacheRefreshesExpiredResponses(t *testing.T) {
	t.Setenv("OSM_CACHE_DIR", "")
	directory := t.TempDir()
	ctx := context.WithValue(context.Background(), cityCacheDirectoryKey{}, directory)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests++; _, _ = w.Write([]byte(`{"elements":[]}`)) }))
	defer server.Close()
	query := "test-query"
	for i := 0; i < 2; i++ {
		if _, err := postOverpassQuery(ctx, server.Client(), server.URL, query); err != nil {
			t.Fatal(err)
		}
	}
	if requests != 1 {
		t.Fatalf("cache not reused: requests=%d", requests)
	}
	file := filepath.Join(directory, fmt.Sprintf("%x.json", sha256.Sum256([]byte(query))))
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := postOverpassQuery(ctx, server.Client(), server.URL, query); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("expired cache not refreshed: requests=%d", requests)
	}
}
