package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFetchDeduplicatesSystemsAndKeepsTerritories(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") != query || r.Header.Get("User-Agent") == "" {
			t.Error("missing query or user agent")
		}
		w.Header().Set("Content-Type", "application/sparql-results+json")
		_, _ = w.Write([]byte(`{"results":{"bindings":[
   {"metro":{"value":"http://www.wikidata.org/entity/Q1"},"metroLabel":{"value":"Metro"},"city":{"value":"http://www.wikidata.org/entity/Q3"},"opened":{"value":"1900-01-01T00:00:00Z"},"openingPrecision":{"value":"11"}},
   {"metro":{"value":"http://www.wikidata.org/entity/Q1"},"metroLabel":{"value":"Metro"},"city":{"value":"http://www.wikidata.org/entity/Q2"},"opened":{"value":"1900-01-01T00:00:00Z"},"openingPrecision":{"value":"11"}},
   {"metro":{"value":"http://www.wikidata.org/entity/Q1"},"metroLabel":{"value":"Metro"},"city":{"value":"http://www.wikidata.org/entity/Q2"},"opened":{"value":"1900-01-01T00:00:00Z"},"openingPrecision":{"value":"11"}}
  ]}}`))
	}))
	defer server.Close()
	got, err := fetch(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "Q1" || len(got[0].Territories) != 2 || got[0].Territories[0].ID != "Q2" || len(got[0].OpeningDates) != 1 {
		t.Fatalf("unexpected catalog: %+v", got)
	}
}

func TestFetchRejectsBadResponses(t *testing.T) {
	for _, body := range []string{`{}`, `{"results":{"bindings":[]}}`, `<html>unavailable</html>`, `{"results":{"bindings":[{"metro":{"value":"invalid"}}]}}`} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
			defer server.Close()
			if _, err := fetch(context.Background(), server.Client(), server.URL); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestFetchKeepsUndatedOperatingMetro(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":{"bindings":[{"metro":{"value":"http://www.wikidata.org/entity/Q494079"},"directMetro":{"value":"true"},"status":{"value":"http://www.wikidata.org/entity/Q55654238"},"country":{"value":"http://www.wikidata.org/entity/Q159"},"city":{"value":"http://www.wikidata.org/entity/Q900"}}]}}`))
	}))
	defer server.Close()
	got, err := fetch(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].OpeningDates) != 0 || !got[0].DirectMetro || got[0].Statuses[0].ID != "Q55654238" {
		t.Fatalf("undated operating metro lost: %+v", got)
	}
}

func TestFetchHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}))
	defer server.Close()
	if _, err := fetch(context.Background(), server.Client(), server.URL); err == nil {
		t.Fatal("expected HTTP error")
	}
}

func TestSaveCatalogProtectsCuratedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	original := []byte("user-edited catalog")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveCatalog(path, catalog{Systems: []system{{entity: entity{ID: "Q494079"}}}}); !os.IsExist(err) {
		t.Fatalf("expected existing-file error, got %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatal("curated file was overwritten")
	}
}

func TestSaveCatalogKeepsReviewedPlacement(t *testing.T) {
	s := system{entity: entity{ID: "Q494079", Name: "Kazan Metro"}}
	s.DirectMetro, s.OtherRail, s.Reasons = false, true, []string{}
	want := catalog{Version: 3, Systems: []system{s}, Review: []system{}}
	path := filepath.Join(t.TempDir(), "data", "catalog.json")
	if err := saveCatalog(path, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got catalog
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("catalog changed: %+v", got)
	}
}
