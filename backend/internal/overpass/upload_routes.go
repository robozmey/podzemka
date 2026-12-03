package overpass

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func fetchUploadedRoutes(ctx context.Context, content domain.MetroContent) (domain.MetroContent, error) {
	query, err := uploadedRoutesQuery(content.Stations)
	if err != nil {
		return domain.MetroContent{}, err
	}
	client := &http.Client{Timeout: 97 * time.Second}
	endpoints := serviceEndpoints("OVERPASS_URL", "https://overpass-api.de/api/interpreter", "https://maps.mail.ru/osm/tools/overpass/api/interpreter", "https://overpass.private.coffee/api/interpreter")
	if configured := strings.TrimSpace(os.Getenv("OVERPASS_URL")); configured != "" {
		endpoints = strings.Split(configured, ",")
	}
	var lastError error
	for _, endpoint := range endpoints {
		attemptCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		data, err := postOverpassQuery(attemptCtx, client, strings.TrimSpace(endpoint), query)
		cancel()
		if err == nil {
			return parseUploadedRoutes(data)
		}
		lastError = err
		if ctx.Err() != nil {
			return domain.MetroContent{}, ctx.Err()
		}
	}
	return domain.MetroContent{}, fmt.Errorf("OSM route endpoints failed: %w", lastError)
}

func parseUploadedRoutes(data []byte) (domain.MetroContent, error) {
	var payload struct {
		Elements []element `json:"elements"`
		Remark   string    `json:"remark"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return domain.MetroContent{}, err
	}
	if payload.Remark != "" {
		return domain.MetroContent{}, fmt.Errorf("incomplete OSM response: %s", payload.Remark)
	}
	var filtered []element
	count := 0
	for _, e := range payload.Elements {
		if e.Type == "relation" {
			if mode := e.Tags["route"]; mode != "" && mode != "subway" {
				continue
			}
			if mode := e.Tags["route_master"]; mode != "" && mode != "subway" {
				continue
			}
			if e.Tags["route"] == "subway" {
				count++
			}
		}
		filtered = append(filtered, e)
	}
	if count == 0 {
		return domain.MetroContent{}, fmt.Errorf("no subway routes in the OSM response; other transport modes are not substituted")
	}
	stations := parseStations(filtered)
	if len(stations) == 0 {
		return domain.MetroContent{}, ErrNoStations
	}
	return buildSchemaWithRoutes(stations, filtered, MapWidth, MapHeight), nil
}

func uploadedRoutesQuery(stations []domain.Station) (string, error) {
	minLat, minLon, maxLat, maxLon := 90.0, 180.0, -90.0, -180.0
	for _, s := range stations {
		if s.Latitude == nil || s.Longitude == nil {
			continue
		}
		minLat = math.Min(minLat, *s.Latitude)
		maxLat = math.Max(maxLat, *s.Latitude)
		minLon = math.Min(minLon, *s.Longitude)
		maxLon = math.Max(maxLon, *s.Longitude)
	}
	if minLat > maxLat {
		return "", fmt.Errorf("station coordinates are required")
	}
	bbox := fmt.Sprintf("%.6f,%.6f,%.6f,%.6f", math.Max(-90, minLat-0.01), math.Max(-180, minLon-0.01), math.Min(90, maxLat+0.01), math.Min(180, maxLon+0.01))
	query := `[out:json][timeout:45];
(node["station"="subway"]["railway"="station"](BBOX);node["subway"="yes"]["railway"="station"](BBOX);)->.stations;
relation["route"="subway"](BBOX)->.routes;
relation(br.routes)["type"="route_master"]["route_master"="subway"]->.masters;
node(r.routes)->.routeNodes;
way(r.routes)->.routeWays;
node(r.routeWays)["public_transport"="stop_position"]->.wayStops;
(.stations; .routeNodes; .wayStops;)->.stationNodes;
relation(bn.stationNodes)["public_transport"="stop_area"]->.stopAreas;
node(r.stopAreas)["railway"="station"]->.areaStations;
(.stations; .routes; .masters; .routeNodes; .routeWays; .wayStops; .stopAreas; .areaStations;);
out body;`
	return strings.ReplaceAll(query, "BBOX", bbox), nil
}
