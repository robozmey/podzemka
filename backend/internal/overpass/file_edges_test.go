package overpass

import (
	"github.com/robozmey/podzemka/backend/internal/domain"
	"strings"
	"testing"
)

func matchingFixture() (domain.MetroContent, domain.MetroContent) {
	lat := 55.0
	lon := []float64{37, 37.01, 37.02}
	var stations []domain.Station
	for i, name := range []string{"A", "B", "C"} {
		stations = append(stations, domain.Station{ID: i + 1, Name: name, Latitude: &lat, Longitude: &lon[i]})
	}
	input := domain.MetroContent{Stations: stations, Lines: []domain.MetroLine{{ID: 1, Ref: "U1", Name: "U1", Color: "#123456", Stations: []int{1, 2, 3}}}}
	routed := domain.MetroContent{Stations: append([]domain.Station(nil), stations...), Lines: []domain.MetroLine{{ID: 1, Ref: "U1", Name: "Actual U1", Color: "#123456", Stations: []int{1, 2, 3}, Edges: [][2]int{{1, 2}, {2, 3}}}}}
	return input, routed
}

func TestEnrichmentRebuildsOnlyRequestedRefs(t *testing.T) {
	input, routed := matchingFixture()
	input.Lines = []domain.MetroLine{
		{ID: 1, Ref: "U1", Name: "Branch", Color: "#123456", Stations: []int{1, 2}},
		{ID: 2, Ref: "U1", Name: "Shared", Color: "#654321", Stations: []int{3}},
	}
	routed.Lines = append(routed.Lines, domain.MetroLine{ID: 2, Ref: "U2", Name: "Other line", Color: "#111111", Stations: []int{1, 3}, Edges: [][2]int{{1, 3}}})
	result, err := enrichFromRoutes(input, routed)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Lines) != 1 || result.Lines[0].Ref != "U1" || len(result.Lines[0].Edges) != 2 {
		t.Fatalf("unexpected network: %+v", result.Lines)
	}
	if input.Lines[0].Edges != nil {
		t.Fatal("input mutated")
	}
}

func TestEnrichmentRejectsGeographicalGuess(t *testing.T) {
	input, routed := matchingFixture()
	routed.Stations[1].Name = "Different station at the same coordinates"
	if _, err := enrichFromRoutes(input, routed); err == nil || !strings.Contains(err.Error(), "matched by name") {
		t.Fatalf("accepted wrong name: %v", err)
	}
}

func TestEnrichmentRejectsAmbiguousIdentity(t *testing.T) {
	input, routed := matchingFixture()
	duplicate := input.Stations[0]
	duplicate.ID = 4
	input.Stations = append(input.Stations, duplicate)
	input.Lines[0].Stations = append(input.Lines[0].Stations, 4)
	if _, err := enrichFromRoutes(input, routed); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("accepted ambiguous station: %v", err)
	}
}

func TestEnrichmentRejectsWrongOrAmbiguousLine(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		input, routed := matchingFixture()
		if duplicate {
			routed.Lines = append(routed.Lines, routed.Lines[0])
		} else {
			routed.Lines[0].Ref = "U2"
		}
		if _, err := enrichFromRoutes(input, routed); err == nil {
			t.Fatal("accepted wrong or ambiguous ref")
		}
	}
}

func TestEnrichmentRejectsGapsWithoutBridging(t *testing.T) {
	input, routed := matchingFixture()
	routed.Lines[0].Edges = [][2]int{{1, 2}}
	if _, err := enrichFromRoutes(input, routed); err == nil {
		t.Fatal("accepted partial topology")
	}
}

func TestLegacyBerlinRefs(t *testing.T) {
	refs, err := expectedLineRefs([]domain.MetroLine{{ID: 1, Name: "Berlin U-Bahn - U1/U2/U3 (translation)", Stations: []int{1, 2}}})
	if err != nil || len(refs) != 3 || len(refs["U1"]) != 2 {
		t.Fatalf("wrong explicit legacy refs: %v %v", refs, err)
	}
	if _, err := expectedLineRefs([]domain.MetroLine{{ID: 1, Name: "Unknown named line"}}); err == nil {
		t.Fatal("guessed a line identity")
	}
}

func TestStationNamesUseOSMAliases(t *testing.T) {
	input, routed := matchingFixture()
	input.Stations[0].Name = "Stra?e (translation)"
	routed.Stations[0].Name = "Localized name"
	routed.Stations[0].Aliases = []string{"U Strasse"}
	if _, err := enrichFromRoutes(input, routed); err != nil {
		t.Fatal(err)
	}
}
