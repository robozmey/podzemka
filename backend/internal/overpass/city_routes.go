package overpass

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func parseCityRoutes(data []byte, boundedCityNames []string) (domain.MetroContent, error) {
	var payload response
	if err := json.Unmarshal(data, &payload); err != nil {
		return domain.MetroContent{}, err
	}
	if payload.Remark != "" {
		return domain.MetroContent{}, fmt.Errorf("неполный ответ Overpass: %s", payload.Remark)
	}
	if boundedCityNames != nil {
		var err error
		payload.Elements, err = selectBoundedNetwork(payload.Elements, boundedCityNames)
		if err != nil {
			return domain.MetroContent{}, err
		}
	}
	stations := parseStations(payload.Elements)
	if len(stations) == 0 {
		return domain.MetroContent{}, ErrNoStations
	}
	routeCount := 0
	for _, e := range payload.Elements {
		if e.Type == "relation" && e.Tags["route"] == "subway" {
			routeCount++
		}
	}
	if routeCount == 0 {
		return buildSchemaWithRoutes(stations, payload.Elements, MapWidth, MapHeight), nil
	}
	elements := withoutEquivalentReverseRoutes(stations, payload.Elements)
	schema := buildSchemaWithRoutes(stations, elements, MapWidth, MapHeight)
	resolver := newStationResolver(stations, elements)
	for _, route := range elements {
		if route.Type != "relation" || route.Tags["route"] != "subway" {
			continue
		}
		stops := resolver.routeStopIDs(route)
		if len(stops) < 2 {
			return domain.MetroContent{}, fmt.Errorf("маршрут OSM %d не содержит последовательности остановок", route.ID)
		}
		for _, id := range stops {
			if _, ok := resolver.resolve(route.ID, id); !ok {
				return domain.MetroContent{}, fmt.Errorf("маршрут OSM %d: не удалось сопоставить остановку %d", route.ID, id)
			}
		}
	}
	used := make(map[int]bool)
	for _, line := range schema.Lines {
		for _, id := range line.Stations {
			used[id] = true
		}
	}
	schema.Stations = filterRouteStations(schema.Stations, used)
	if err := schema.ValidateConnections(); err != nil {
		return domain.MetroContent{}, err
	}
	return schema, nil
}

func filterRouteStations(stations []domain.Station, used map[int]bool) []domain.Station {
	result := stations[:0]
	for _, station := range stations {
		if used[station.ID] {
			result = append(result, station)
		}
	}
	return result
}

func withoutEquivalentReverseRoutes(stations []importedStation, elements []element) []element {
	resolver := newStationResolver(stations, elements)
	directions := make(map[string][][]element)
	result := make([]element, 0, len(elements))
	for _, route := range elements {
		ref := strings.TrimSpace(route.Tags["ref"])
		if route.Type == "relation" && route.Tags["route"] == "subway" && ref != "" {
			key := resolver.lineKeys[route.ID] + "\x00" + ref
			stops := explicitDirection(resolver, route)
			if len(stops) >= 2 {
				duplicate := false
				for _, other := range directions[key] {
					if isEquivalentReverse(other, stops) {
						duplicate = true
						break
					}
				}
				if duplicate {
					continue
				}
				directions[key] = append(directions[key], stops)
			}
		}
		result = append(result, route)
	}
	return result
}

func explicitDirection(resolver *stationResolver, route element) []element {
	var stops []element
	for _, member := range route.Members {
		if !isRouteStop(member) {
			continue
		}
		node, exists := resolver.nodes[member.Ref]
		if !exists || relationName(node) == "" {
			return nil
		}
		if _, ok := resolver.resolve(route.ID, member.Ref); !ok {
			return nil
		}
		stops = append(stops, node)
	}
	return stops
}

func isEquivalentReverse(a, b []element) bool {
	if len(a) != len(b) {
		return false
	}
	for i, x := range a {
		y := b[len(b)-1-i]
		if stationIdentity(relationName(x)) != stationIdentity(relationName(y)) {
			return false
		}
		if math.Sqrt(squaredGeoDistance(importedStation{lat: x.Lat, lon: x.Lon}, importedStation{lat: y.Lat, lon: y.Lon}))*math.Pi/180*6371000 > 160 {
			return false
		}
	}
	return true
}
