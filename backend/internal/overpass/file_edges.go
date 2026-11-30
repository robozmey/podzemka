package overpass

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

// EnrichContentEdges obtains OSM routes for an already normalized schema and
// maps the route connections back to the station IDs from the uploaded file.
// Station names and years from the uploaded file are preserved.
func EnrichContentEdges(ctx context.Context, cityName string, content domain.MetroContent) (domain.MetroContent, error) {
	cityName = strings.TrimSpace(strings.SplitN(cityName, " (", 2)[0])
	if cityName == "" {
		return content, fmt.Errorf("не указано название города для поиска маршрутов")
	}
	if !hasCoordinates(content.Stations) {
		return content, fmt.Errorf("у станций нет координат для сопоставления маршрутов")
	}

	routed, err := FetchCity(ctx, cityName)
	if err != nil {
		return content, err
	}
	stationMap := matchStations(content.Stations, routed.Stations)
	if len(stationMap) == 0 {
		return content, fmt.Errorf("не удалось сопоставить станции с OSM")
	}

	result := content
	result.Lines = append([]domain.MetroLine(nil), content.Lines...)
	usedLines := make(map[int]bool)
	for index := range result.Lines {
		if len(result.Lines[index].Edges) > 0 {
			continue
		}
		bestRoute := -1
		bestScore := 0
		for routeIndex, routeLine := range routed.Lines {
			if usedLines[routeIndex] {
				continue
			}
			score := lineOverlap(result.Lines[index].Stations, routeLine.Stations, stationMap)
			if score > bestScore {
				bestScore, bestRoute = score, routeIndex
			}
		}
		if bestRoute < 0 {
			continue
		}
		mappedEdges := make([][2]int, 0, len(routed.Lines[bestRoute].Edges))
		for _, edge := range routed.Lines[bestRoute].Edges {
			from, fromOK := stationMap[int64(edge[0])]
			to, toOK := stationMap[int64(edge[1])]
			if fromOK && toOK && from != to {
				mappedEdges = append(mappedEdges, [2]int{from, to})
			}
		}
		if len(mappedEdges) > 0 {
			result.Lines[index].Edges = mappedEdges
			usedLines[bestRoute] = true
		}
	}
	return result, nil
}

func hasCoordinates(stations []domain.Station) bool {
	return len(stations) > 0 && stations[0].Latitude != nil && stations[0].Longitude != nil
}

func matchStations(uploaded, routed []domain.Station) map[int64]int {
	result := make(map[int64]int)
	for _, source := range routed {
		if source.Latitude == nil || source.Longitude == nil {
			continue
		}
		bestID, bestDistance := 0, math.MaxFloat64
		for _, target := range uploaded {
			if target.Latitude == nil || target.Longitude == nil {
				continue
			}
			dLat := *source.Latitude - *target.Latitude
			dLon := *source.Longitude - *target.Longitude
			distance := dLat*dLat + dLon*dLon
			if distance < bestDistance {
				bestID, bestDistance = target.ID, distance
			}
		}
		if bestID > 0 && bestDistance <= 0.004*0.004 {
			result[int64(source.ID)] = bestID
		}
	}
	return result
}

func lineOverlap(uploadedIDs, routedIDs []int, stationMap map[int64]int) int {
	routedSet := make(map[int]bool)
	for _, id := range routedIDs {
		if mapped, ok := stationMap[int64(id)]; ok {
			routedSet[mapped] = true
		}
	}
	score := 0
	for _, id := range uploadedIDs {
		if routedSet[id] {
			score++
		}
	}
	return score
}
