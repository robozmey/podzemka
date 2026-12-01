package overpass

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

const (
	nominatimSearchURL = "https://nominatim.openstreetmap.org/search"
	maxImportResponse  = 10 << 20
	geocoderAttempt    = 15 * time.Second
	overpassAttempt    = 95 * time.Second
	overpassFallback   = 25 * time.Second
)

var (
	ErrCityAreaNotFound  = errors.New("не найдена административная граница города")
	ErrCityRoutesInvalid = errors.New("не удалось построить схему по маршрутам OSM")
)

type httpDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type placeResult struct {
	OSMType     string            `json:"osm_type"`
	OSMID       int64             `json:"osm_id"`
	Category    string            `json:"category"`
	Type        string            `json:"type"`
	BoundingBox []string          `json:"boundingbox"`
	Name        string            `json:"name"`
	Names       map[string]string `json:"namedetails"`
	Address     struct {
		Country string `json:"country"`
	} `json:"address"`
}

type cityArea struct {
	id     int64
	bounds string
	names  []string
}

func overpassBounds(box []string) string {
	if len(box) != 4 {
		return ""
	}
	var values [4]float64
	for i, s := range box {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return ""
		}
		values[i] = f
	}
	south, north, west, east := values[0], values[1], values[2], values[3]
	if south < -90 || north > 90 || west < -180 || east > 180 || south >= north || west >= east {
		return ""
	}
	return fmt.Sprintf("%.7f,%.7f,%.7f,%.7f", south, west, north, east)
}

type cityCacheDirectoryKey struct{}

func FetchCity(ctx context.Context, name string) (domain.MetroContent, error) {
	if _, configured := os.LookupEnv("OSM_CACHE_DIR"); !configured {
		ctx = context.WithValue(ctx, cityCacheDirectoryKey{}, filepath.Join("tmp", "osm-cache"))
	}
	client := &http.Client{Timeout: 97 * time.Second}
	return fetchCityWithFallbacks(ctx, name, client,
		serviceEndpoints("NOMINATIM_URL", nominatimSearchURL, "https://nominatim.openstreetmap.fr/search", "https://photon.komoot.io/api/"),
		serviceEndpoints("OVERPASS_URL", "https://overpass-api.de/api/interpreter", "https://maps.mail.ru/osm/tools/overpass/api/interpreter", "https://overpass.private.coffee/api/interpreter"),
	)
}

func fetchCity(ctx context.Context, name string, client httpDoer, nominatimURL, overpassURL string) (domain.MetroContent, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.MetroContent{}, errors.New("укажите название города")
	}

	areaID, err := findCityArea(ctx, client, nominatimURL, name)
	if err != nil {
		return domain.MetroContent{}, err
	}
	return fetchArea(ctx, name, client, areaID, overpassURL)
}

func fetchCityWithFallbacks(ctx context.Context, name string, client httpDoer, nominatimURLs, overpassURLs []string) (domain.MetroContent, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.MetroContent{}, errors.New("укажите название города")
	}

	var area cityArea
	var lastError error
	var routeError error
	for index, endpoint := range nominatimURLs {
		started := time.Now()
		attemptCtx, cancel := context.WithTimeout(ctx, geocoderAttempt)
		area, lastError = locateCityArea(attemptCtx, client, endpoint, name)
		cancel()
		log.Printf("OSM geocoder attempt %d/%d took %s: %v", index+1, len(nominatimURLs), time.Since(started).Round(time.Millisecond), lastError)
		if lastError == nil {
			break
		}
		if ctx.Err() != nil {
			return domain.MetroContent{}, fmt.Errorf("Nominatim geocoding: %w (last error: %v)", ctx.Err(), lastError)
		}
	}
	if lastError != nil {
		return domain.MetroContent{}, fmt.Errorf("Nominatim endpoints недоступны: %w", lastError)
	}
	if area.bounds != "" {
		content, err := fetchBoundedMirrors(ctx, client, overpassURLs, area)
		if err == nil {
			return content, nil
		}
		if errors.Is(err, ErrCityRoutesInvalid) {
			routeError = err
		}
		if ctx.Err() != nil {
			return domain.MetroContent{}, ctx.Err()
		}
	}

	for index, endpoint := range overpassURLs {
		attemptTimeout := overpassFallback
		if index == 0 {
			attemptTimeout = overpassAttempt
		}
		if area.bounds != "" {
			attemptTimeout = min(attemptTimeout, 12*time.Second)
		}
		started := time.Now()
		attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
		content, err := fetchArea(attemptCtx, name, client, area.id, endpoint)
		cancel()
		log.Printf("OSM Overpass attempt %d/%d took %s: %v", index+1, len(overpassURLs), time.Since(started).Round(time.Millisecond), err)
		if err == nil {
			return content, nil
		}
		lastError = err
		if errors.Is(err, ErrCityRoutesInvalid) {
			routeError = err
		}
		if ctx.Err() != nil {
			return domain.MetroContent{}, fmt.Errorf("Overpass stage: %w (last error: %v)", ctx.Err(), lastError)
		}
	}
	if routeError != nil {
		return domain.MetroContent{}, routeError
	}
	return domain.MetroContent{}, fmt.Errorf("все Overpass endpoints недоступны или не вернули маршруты: %w", lastError)
}

func fetchBoundedMirrors(ctx context.Context, client httpDoer, endpoints []string, area cityArea) (domain.MetroContent, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	type result struct {
		content domain.MetroContent
		err     error
	}
	results := make(chan result, len(endpoints))
	query := boundedRoutesQuery(area.bounds)
	for _, endpoint := range endpoints {
		go func(endpoint string) {
			started := time.Now()
			content, err := fetchRouteQuery(ctx, client, endpoint, query, area.names)
			log.Printf("OSM bounded mirror %s took %s: %v", endpoint, time.Since(started).Round(time.Millisecond), err)
			results <- result{content, err}
		}(endpoint)
	}
	var lastError, routeError error
	for range endpoints {
		select {
		case <-ctx.Done():
			if routeError != nil {
				return domain.MetroContent{}, routeError
			}
			return domain.MetroContent{}, ctx.Err()
		case result := <-results:
			if result.err == nil {
				return result.content, nil
			}
			lastError = result.err
			if errors.Is(result.err, ErrCityRoutesInvalid) {
				routeError = result.err
			}
		}
	}
	if routeError != nil {
		return domain.MetroContent{}, routeError
	}
	return domain.MetroContent{}, lastError
}

func serviceEndpoints(variable string, defaults ...string) []string {
	configured := strings.Split(os.Getenv(variable), ",")
	endpoints := make([]string, 0, len(configured)+len(defaults))
	seen := make(map[string]bool)
	for _, endpoint := range append(configured, defaults...) {
		endpoint = strings.TrimSpace(endpoint)
		if endpoint == "" || seen[endpoint] {
			continue
		}
		seen[endpoint] = true
		endpoints = append(endpoints, endpoint)
	}
	return endpoints
}

func fetchArea(ctx context.Context, _ string, client httpDoer, areaID int64, overpassURL string) (domain.MetroContent, error) {
	return fetchRouteQuery(ctx, client, overpassURL, stationsQuery(areaID), nil)
}

func fetchRouteQuery(ctx context.Context, client httpDoer, endpoint, query string, boundedCityNames []string) (domain.MetroContent, error) {
	data, err := postOverpassQuery(ctx, client, endpoint, query)
	if err != nil {
		return domain.MetroContent{}, fmt.Errorf("запрос станций Overpass: %w", err)
	}
	schema, err := parseCityRoutes(data, boundedCityNames)
	if err != nil {
		return domain.MetroContent{}, fmt.Errorf("%w: %w", ErrCityRoutesInvalid, err)
	}
	if err := schema.Validate(); err != nil {
		return domain.MetroContent{}, fmt.Errorf("проверить схему города: %w", err)
	}
	if len(schema.Stations) >= 20 && len(schema.Lines) < 2 {
		return domain.MetroContent{}, errors.New("OSM вернул станции, но не вернул маршруты метро: схема выглядит как одна ошибочная линия")
	}
	return schema, nil
}

func postOverpassQuery(ctx context.Context, client httpDoer, overpassURL, query string) ([]byte, error) {
	var cacheFile string
	directory := os.Getenv("OSM_CACHE_DIR")
	if directory == "" {
		directory, _ = ctx.Value(cityCacheDirectoryKey{}).(string)
	}
	if directory != "" {
		cacheFile = filepath.Join(directory, fmt.Sprintf("%x.json", sha256.Sum256([]byte(query))))
		if info, err := os.Stat(cacheFile); err == nil && time.Since(info.ModTime()) < 24*time.Hour {
			if data, err := os.ReadFile(cacheFile); err == nil && json.Valid(data) {
				return data, nil
			}
		}
	}
	form := url.Values{"data": {query}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, overpassURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("подготовить запрос Overpass: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", osmUserAgent())

	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("запрос Overpass: %w", err)
	}
	defer response.Body.Close()
	data, err := readAPIResponse(response)
	if err == nil && cacheFile != "" && json.Valid(data) {
		var payload struct {
			Remark string `json:"remark"`
		}
		if json.Unmarshal(data, &payload) == nil && payload.Remark == "" {
			if mkdirErr := os.MkdirAll(filepath.Dir(cacheFile), 0755); mkdirErr == nil {
				_ = os.WriteFile(cacheFile, data, 0600)
			}
		}
	}
	return data, err
}

func findCityArea(ctx context.Context, client httpDoer, endpoint, name string) (int64, error) {
	area, err := locateCityArea(ctx, client, endpoint, name)
	return area.id, err
}

func locateCityArea(ctx context.Context, client httpDoer, endpoint, name string) (cityArea, error) {
	if strings.Contains(endpoint, "photon.komoot.io") {
		id, err := findCityAreaPhoton(ctx, client, endpoint, name)
		return cityArea{id: id}, err
	}

	parsedURL, err := url.Parse(endpoint)
	if err != nil {
		return cityArea{}, fmt.Errorf("адрес Nominatim некорректен: %w", err)
	}
	query := parsedURL.Query()
	query.Set("q", strings.TrimSpace(name))
	query.Set("format", "jsonv2")
	query.Set("addressdetails", "1")
	query.Set("namedetails", "1")
	query.Set("limit", "20")
	parsedURL.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return cityArea{}, fmt.Errorf("подготовить запрос Nominatim: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Accept-Language", "ru")
	request.Header.Set("User-Agent", osmUserAgent())

	response, err := client.Do(request)
	if err != nil {
		return cityArea{}, fmt.Errorf("запрос Nominatim: %w", err)
	}
	defer response.Body.Close()
	data, err := readAPIResponse(response)
	if err != nil {
		return cityArea{}, fmt.Errorf("Nominatim: %w", err)
	}

	var places []placeResult
	if err := json.Unmarshal(data, &places); err != nil {
		return cityArea{}, fmt.Errorf("разобрать ответ Nominatim: %w", err)
	}
	for _, place := range places {
		isAdministrativeBoundary := place.Category == "boundary" && place.Type == "administrative"
		isNamedCityArea := place.Category == "place" && (place.Type == "city" || place.Type == "town")
		if (!isAdministrativeBoundary && !isNamedCityArea) || place.OSMID <= 0 {
			continue
		}
		area := cityArea{bounds: overpassBounds(place.BoundingBox), names: append([]string{name, place.Name}, localizedNames(place.Names, "name")...)}
		switch place.OSMType {
		case "relation":
			area.id = 3_600_000_000 + place.OSMID
			return area, nil
		case "way":
			area.id = 2_400_000_000 + place.OSMID
			return area, nil
		}
	}
	return cityArea{}, fmt.Errorf("%w: «%s» в России", ErrCityAreaNotFound, name)
}

type photonResponse struct {
	Features []struct {
		Properties struct {
			OSMType     string `json:"osm_type"`
			OSMID       int64  `json:"osm_id"`
			Type        string `json:"type"`
			CountryCode string `json:"countrycode"`
		} `json:"properties"`
	} `json:"features"`
}

func findCityAreaPhoton(ctx context.Context, client httpDoer, endpoint, name string) (int64, error) {
	parsedURL, err := url.Parse(endpoint)
	if err != nil {
		return 0, fmt.Errorf("адрес Photon некорректен: %w", err)
	}
	query := parsedURL.Query()
	query.Set("q", strings.TrimSpace(name))
	query.Set("limit", "20")
	parsedURL.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return 0, fmt.Errorf("подготовить запрос Photon: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Accept-Language", "ru,en")
	request.Header.Set("User-Agent", osmUserAgent())

	response, err := client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("запрос Photon: %w", err)
	}
	defer response.Body.Close()
	data, err := readAPIResponse(response)
	if err != nil {
		return 0, fmt.Errorf("Photon: %w", err)
	}

	var places photonResponse
	if err := json.Unmarshal(data, &places); err != nil {
		return 0, fmt.Errorf("разобрать ответ Photon: %w", err)
	}
	for _, place := range places.Features {
		if place.Properties.OSMID <= 0 || (place.Properties.Type != "city" && place.Properties.Type != "town") {
			continue
		}
		switch strings.ToUpper(place.Properties.OSMType) {
		case "R":
			return 3_600_000_000 + place.Properties.OSMID, nil
		case "W":
			return 2_400_000_000 + place.Properties.OSMID, nil
		}
	}
	return 0, fmt.Errorf("%w: «%s»", ErrCityAreaNotFound, name)
}

func stationsQuery(areaID int64) string {
	return fmt.Sprintf(`[out:json][timeout:60];
area(%d)->.city;
(node["railway"="station"]["station"="subway"](area.city);
 node["railway"="station"]["subway"="yes"](area.city);)->.stations;
node.stations["construction"!~".*"]["proposed"!~".*"]["disused"!~".*"]["abandoned"!~".*"]->.stations;
relation["route"="subway"](area.city)->.routes;
relation(br.routes)["type"="route_master"]["route_master"="subway"]->.masters;
node(r.routes)->.routeNodes;
way(r.routes)->.routeWays;
(node(r.routeWays)["railway"~"^(station|stop)$"]; node(r.routeWays)["public_transport"="stop_position"];)->.wayStops;
(.stations; .routeNodes; .wayStops;)->.stationNodes;
relation(bn.stationNodes)["public_transport"="stop_area"]->.stopAreas;
node(r.stopAreas)["railway"="station"]->.areaStations;
(node(around.stationNodes:300)["railway"="station"]["station"="subway"];
 node(around.stationNodes:300)["railway"="station"]["subway"="yes"];)->.nearbyStations;
(.stations; .routes; .masters; .routeNodes; .routeWays; .wayStops; .stopAreas; .areaStations; .nearbyStations;);
out body;
`, areaID)
}

func boundedRoutesQuery(bounds string) string {
	return fmt.Sprintf(`[out:json][timeout:35];
relation[route=subway](%s)->.routes;
relation(br.routes)[type=route_master][route_master=subway]->.masters;
node(r.routes)->.stops;
way(r.routes)->.routeWays;
(node(r.routeWays)[railway~"^(station|stop)$"];node(r.routeWays)[public_transport=stop_position];)->.wayStops;
(.stops;.wayStops;)->.stopNodes;
relation(bn.stopNodes)[public_transport=stop_area]->.areas;
node(r.areas)[railway=station]->.stations;
(node(around.stopNodes:300)[railway=station][station=subway];
 node(around.stopNodes:300)[railway=station][subway=yes];)->.nearbyStations;
(.routes;.masters;.stops;.routeWays;.wayStops;.areas;.stations;.nearbyStations;);out body;`, bounds)
}

func osmUserAgent() string {
	if email := strings.TrimSpace(os.Getenv("OSM_CONTACT_EMAIL")); email != "" {
		return "Podzemka city importer (" + email + ")"
	}
	return "Podzemka city importer"
}

func readAPIResponse(response *http.Response) ([]byte, error) {
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("сервер вернул HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxImportResponse+1))
	if err != nil {
		return nil, fmt.Errorf("прочитать ответ сервера: %w", err)
	}
	if len(data) > maxImportResponse {
		return nil, errors.New("ответ сервера превышает 10 МБ")
	}
	return data, nil
}
