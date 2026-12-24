package stationwatch

import (
	"math"
	"sort"
	"strings"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

type ChangeKind string

const (
	StationAppeared ChangeKind = "appeared"
	StationMissing  ChangeKind = "missing"
)

type Change struct {
	Kind    ChangeKind
	Station domain.Station
}

const stationMatchRadiusMeters = 300.0

func Compare(databaseStations, osmStations []domain.Station) []Change {
	matchedOSM := make([]bool, len(osmStations))
	matchedDatabase := make([]bool, len(databaseStations))

	matchBy := func(identity func(domain.Station) string) {
		osmByIdentity := make(map[string][]int)
		for i, station := range osmStations {
			key := identity(station)
			if key != "" {
				osmByIdentity[key] = append(osmByIdentity[key], i)
			}
		}
		for i, station := range databaseStations {
			if matchedDatabase[i] {
				continue
			}
			key := identity(station)
			if key == "" {
				continue
			}
			for _, osmIndex := range osmByIdentity[key] {
				if !matchedOSM[osmIndex] {
					matchedDatabase[i] = true
					matchedOSM[osmIndex] = true
					break
				}
			}
		}
	}

	matchBy(func(station domain.Station) string {
		return station.WikidataID
	})
	matchBy(func(station domain.Station) string {
		return normalizeStationName(station.Name)
	})

	for databaseIndex, databaseStation := range databaseStations {
		if matchedDatabase[databaseIndex] || databaseStation.Latitude == nil || databaseStation.Longitude == nil {
			continue
		}
		closestIndex, closestDistance := -1, stationMatchRadiusMeters
		for osmIndex, osmStation := range osmStations {
			if matchedOSM[osmIndex] || osmStation.Latitude == nil || osmStation.Longitude == nil {
				continue
			}
			distance := stationDistanceMeters(databaseStation, osmStation)
			if distance <= closestDistance {
				closestIndex, closestDistance = osmIndex, distance
			}
		}
		if closestIndex >= 0 {
			matchedDatabase[databaseIndex] = true
			matchedOSM[closestIndex] = true
		}
	}

	changes := make([]Change, 0)
	for i, station := range databaseStations {
		if !matchedDatabase[i] {
			changes = append(changes, Change{Kind: StationMissing, Station: station})
		}
	}
	for i, station := range osmStations {
		if !matchedOSM[i] {
			changes = append(changes, Change{Kind: StationAppeared, Station: station})
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		left, right := changes[i], changes[j]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		return normalizeStationName(left.Station.Name) < normalizeStationName(right.Station.Name)
	})
	return changes
}

func normalizeStationName(name string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(name))), " ")
}

func stationDistanceMeters(a, b domain.Station) float64 {
	const earthRadiusMeters = 6_371_000
	lat1, lon1 := *a.Latitude*math.Pi/180, *a.Longitude*math.Pi/180
	lat2, lon2 := *b.Latitude*math.Pi/180, *b.Longitude*math.Pi/180
	dLat, dLon := lat2-lat1, lon2-lon1
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(h))
}
