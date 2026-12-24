package stationwatch

import (
	"testing"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func TestCompareFindsAddedAndMissingStations(t *testing.T) {
	database := []domain.Station{{ID: 1, Name: "Central"}, {ID: 2, Name: "Old Station"}}
	osm := []domain.Station{{ID: 1, Name: "Central"}, {ID: 3, Name: "New Station"}}

	changes := Compare(database, osm)
	if len(changes) != 2 {
		t.Fatalf("got %d changes, want 2: %+v", len(changes), changes)
	}
	if changes[0].Kind != StationAppeared || changes[0].Station.Name != "New Station" {
		t.Fatalf("first change=%+v, want newly appeared station", changes[0])
	}
	if changes[1].Kind != StationMissing || changes[1].Station.Name != "Old Station" {
		t.Fatalf("second change=%+v, want missing station", changes[1])
	}
}

func TestCompareMatchesRenamedStationByNearbyCoordinates(t *testing.T) {
	lat, lon := 55.75, 37.61
	database := []domain.Station{{ID: 1, Name: "Old Name", Latitude: &lat, Longitude: &lon}}
	osm := []domain.Station{{ID: 2, Name: "New Name", Latitude: &lat, Longitude: &lon}}

	if changes := Compare(database, osm); len(changes) != 0 {
		t.Fatalf("same nearby station reported as changed: %+v", changes)
	}
}

func TestComparePrefersWikidataIdentity(t *testing.T) {
	database := []domain.Station{{ID: 1, Name: "Old Name", WikidataID: "Q123"}}
	osm := []domain.Station{{ID: 2, Name: "New Name", WikidataID: "Q123"}}

	if changes := Compare(database, osm); len(changes) != 0 {
		t.Fatalf("same Wikidata station reported as changed: %+v", changes)
	}
}
