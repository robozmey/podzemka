package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/robozmey/podzemka/backend/internal/stationwatch"
)

func TestWriteReportCreatesParentDirectoryAndJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reports", "stations.json")
	want := stationwatch.CheckReport{
		CheckedAt: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
		Cities: []stationwatch.CityReport{{
			Name:             "City",
			Slug:             "city",
			Status:           "checked",
			AppearedStations: []string{"New Station"},
		}},
	}

	if err := writeReport(path, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got stationwatch.CheckReport
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Cities) != 1 || got.Cities[0].AppearedStations[0] != "New Station" {
		t.Fatalf("unexpected report contents: %+v", got)
	}
}
