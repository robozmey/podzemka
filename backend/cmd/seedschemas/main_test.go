package main

import (
	"encoding/json"
	"github.com/robozmey/podzemka/backend/internal/domain"
	"testing"
)

func TestSeedSchemas(t *testing.T) {
	for slug, counts := range map[string][2]int{"saint-petersburg": {75, 6}} {
		schema := loadSchema(domain.City{Slug: slug})
		content := domain.MetroContent{Stations: schema.Stations, Lines: schema.Lines}
		if err := content.Validate(); err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
		if len(content.Stations) != counts[0] || len(content.Lines) != counts[1] {
			t.Fatalf("%s: unexpected counts", slug)
		}
		coordinates, years := 0, 0
		for _, station := range content.Stations {
			if station.X < 0 || station.X > 700 || station.Y < 0 || station.Y > 420 {
				t.Fatalf("station %d is outside schematic bounds: %d,%d", station.ID, station.X, station.Y)
			}
			if station.Latitude != nil && station.Longitude != nil {
				coordinates++
			}
			if station.Year != 0 {
				years++
			}
		}
		if coordinates != 72 || years != 75 {
			t.Fatalf("merged data lost: %d coordinates, %d years", coordinates, years)
		}
		for _, line := range content.Lines {
			if len(line.Edges) != len(line.Stations)-1 {
				t.Fatalf("line %d has incomplete connections", line.ID)
			}
		}
		data, err := json.Marshal(content)
		if err != nil {
			t.Fatal(err)
		}
		var decoded domain.MetroContent
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		if slug == "saint-petersburg" && decoded.Stations[0].Year != 1982 {
			t.Fatal("opening year lost")
		}
	}
}
