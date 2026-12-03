package overpass

import (
	"errors"
	"slices"
	"testing"
)

func TestBoundedNetworkUsesSharedIdentityAndRouteMasters(t *testing.T) {
	selected := subwayRoute(20, "1", 1, 2)
	selected.Tags["network"], selected.Tags["network:wikidata"] = "北京市轨道交通", "Q123"
	variant := subwayRoute(21, "2", 3, 4)
	variant.Tags["network"], variant.Tags["network:wikidata"] = "Capital Rail", "Q123"
	variant.Tags["operator"] = "Different operator"
	unnamed := subwayRoute(22, "3", 5, 6)
	short := subwayRoute(23, "4", 7, 8)
	short.Tags["network"] = "Capital Rail"
	neighbor := subwayRoute(24, "1", 9, 10)
	neighbor.Tags["network"], neighbor.Tags["network:wikidata"] = "Neighbor Metro", "Q456"
	master := element{Type: "relation", ID: 100, Tags: map[string]string{
		"type": "route_master", "route_master": "subway", "network": "Capital Rail", "network:wikidata": "Q123",
	}, Members: []relationMember{{Type: "relation", Ref: unnamed.ID}}}
	result, err := selectBoundedNetwork([]element{selected, variant, unnamed, short, neighbor, master}, []string{"Capital", "北京市"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, e := range result {
		if subwayRouteElement(e) {
			ids = append(ids, e.ID)
			if e.Tags["network:wikidata"] != "Q123" {
				t.Errorf("route %d lost network identifier", e.ID)
			}
		}
	}
	if !slices.Equal(ids, []int64{20, 21, 22, 23}) {
		t.Errorf("selected routes = %v", ids)
	}
}

func TestBoundedNetworkRejectsTwoMatchingIdentifiers(t *testing.T) {
	north := subwayRoute(20, "1", 1, 2)
	north.Tags["network"], north.Tags["network:wikidata"] = "Metro de Palma", "Q123"
	south := subwayRoute(21, "1", 3, 4)
	south.Tags["network"], south.Tags["network:wikidata"] = "Palma Metro", "Q456"
	for _, name := range []string{"Palma", "Unknown City"} {
		if _, err := selectBoundedNetwork([]element{north, south}, []string{name}); !errors.Is(err, ErrCityNetworkAmbiguous) {
			t.Errorf("expected ambiguity for %q, got %v", name, err)
		}
	}
}

func TestBoundedNetworkWithoutTagsRequiresConnectedRoutes(t *testing.T) {
	for _, connected := range []bool{true, false} {
		second := subwayRoute(21, "2", 3, 4)
		if connected {
			second = subwayRoute(21, "2", 2, 3)
		}
		elements := []element{
			stationNode(1, "A", 37, "1980"), stationNode(2, "B", 37.01, "1980"),
			stationNode(3, "C", 37.02, "1980"), stationNode(4, "D", 37.03, "1980"),
			subwayRoute(20, "1", 1, 2), second,
		}
		_, err := selectBoundedNetwork(elements, []string{"City"})
		if connected && err != nil {
			t.Fatalf("connected unnamed network rejected: %v", err)
		}
		if !connected && !errors.Is(err, ErrCityNetworkAmbiguous) {
			t.Fatalf("disconnected networks accepted: %v", err)
		}
	}
}
