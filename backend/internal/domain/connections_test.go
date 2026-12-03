package domain

import "testing"

func TestConnectionsRejectDisconnectedComponentsAndUnusedStations(t *testing.T) {
	stations := []Station{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}
	for _, line := range []MetroLine{
		{ID: 1, Stations: []int{1, 2, 3, 4}, Edges: [][2]int{{1, 2}, {3, 4}}},
		{ID: 1, Stations: []int{1, 2}, Edges: [][2]int{{1, 2}}},
	} {
		if err := (MetroContent{Stations: stations, Lines: []MetroLine{line}}).ValidateConnections(); err == nil {
			t.Fatal("accepted incomplete topology")
		}
	}
}
