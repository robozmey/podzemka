package overpass

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

const (
	nominatimSearchURL     = "https://nominatim.openstreetmap.org/search"
	maxImportResponse      = 10 << 20
	geocoderAttempt        = 15 * time.Second
	overpassAttempt        = 95 * time.Second
	overpassBoundedAttempt = 45 * time.Second
)

var (
	ErrCityAreaNotFound   = errors.New("не найдена административная граница города")
	ErrCityRoutesInvalid  = errors.New("не удалось построить схему по маршрутам OSM")
	ErrOSMResponseInvalid = errors.New("некорректный ответ сервера OSM")
	ErrOverpassRuntime    = errors.New("Overpass не выполнил запрос")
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
type freshOSMDataKey struct{}

func FetchCity(ctx context.Context, name string) (domain.MetroContent, error) {
	return fetchCityCached(ctx, name, false)
}

func FetchCityFresh(ctx context.Context, name string) (domain.MetroContent, error) {
	return fetchCityCached(ctx, name, true)
}

func fetchCityCached(ctx context.Context, name string, fresh bool) (domain.MetroContent, error) {
	if fresh {
		ctx = context.WithValue(ctx, freshOSMDataKey{}, true)
	}
	if !fresh {
		if _, configured := os.LookupEnv("OSM_CACHE_DIR"); !configured {
			ctx = context.WithValue(ctx, cityCacheDirectoryKey{}, filepath.Join("tmp", "osm-cache"))
		}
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

	area, err := locateCityArea(ctx, client, nominatimURL, name)
	if err != nil {
		return domain.MetroContent{}, err
	}
	if area.id == 0 {
		return fetchRouteQuery(ctx, client, overpassURL, boundedRoutesQuery(area.bounds), area.names)
	}
	return fetchArea(ctx, name, client, area.id, overpassURL)
}

func fetchCityWithFallbacks(ctx context.Context, name string, client httpDoer, nominatimURLs, overpassURLs []string) (domain.MetroContent, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.MetroContent{}, errors.New("укажите название города")
	}

	var area cityArea
	var lastError error
	var geocoderErrors []error
	for index, endpoint := range nominatimURLs {
		started := time.Now()
		attemptCtx, cancel := context.WithTimeout(ctx, geocoderAttempt)
		area, lastError = locateCityArea(attemptCtx, client, endpoint, name)
		cancel()
		log.Printf("OSM geocoder attempt %d/%d took %s: %v", index+1, len(nominatimURLs), time.Since(started).Round(time.Millisecond), lastError)
		if lastError == nil {
			break
		}
		geocoderErrors = append(geocoderErrors, fmt.Errorf("Nominatim %s: %w", endpoint, lastError))
		if ctx.Err() != nil {
			return domain.MetroContent{}, attemptErrors("поиск города", geocoderErrors, ctx.Err())
		}
	}
	if lastError != nil || len(nominatimURLs) == 0 {
		return domain.MetroContent{}, attemptErrors("не удалось определить область города", geocoderErrors, nil)
	}
	var overpassErrors []error
	log.Printf("OSM city %q: area=%d bounds=%s", name, area.id, area.bounds)
	if area.bounds != "" {
		content, err := fetchBoundedMirrors(ctx, client, overpassURLs, area)
		if err == nil {
			return content, nil
		}
		overpassErrors = append(overpassErrors, err)
		if ctx.Err() != nil {
			return domain.MetroContent{}, attemptErrors("получение маршрутов Overpass", overpassErrors, ctx.Err())
		}
	}
	if area.id == 0 {
		return domain.MetroContent{}, attemptErrors("получение маршрутов Overpass по координатам города", overpassErrors, nil)
	}

	for index, endpoint := range overpassURLs {
		if ctx.Err() != nil {
			return domain.MetroContent{}, attemptErrors("получение маршрутов Overpass", overpassErrors, ctx.Err())
		}
		started := time.Now()
		attemptCtx, cancel := context.WithTimeout(ctx, overpassAttempt)
		content, err := fetchArea(attemptCtx, name, client, area.id, endpoint)
		cancel()
		log.Printf("OSM Overpass attempt %d/%d took %s: %v", index+1, len(overpassURLs), time.Since(started).Round(time.Millisecond), err)
		if err == nil {
			return content, nil
		}
		overpassErrors = append(overpassErrors, fmt.Errorf("Overpass area %s: %w", endpoint, err))
		if ctx.Err() != nil {
			return domain.MetroContent{}, attemptErrors("получение маршрутов Overpass", overpassErrors, ctx.Err())
		}
	}
	return domain.MetroContent{}, attemptErrors("получение маршрутов Overpass", overpassErrors, nil)
}

func attemptErrors(stage string, attempts []error, cause error) error {
	all := append([]error(nil), attempts...)
	if cause != nil {
		all = append(all, cause)
	}
	if len(all) == 0 {
		return fmt.Errorf("%s: не настроены серверы", stage)
	}
	return fmt.Errorf("%s: %w", stage, errors.Join(all...))
}

func fetchBoundedMirrors(ctx context.Context, client httpDoer, endpoints []string, area cityArea) (domain.MetroContent, error) {
	ctx, cancel := context.WithTimeout(ctx, overpassBoundedAttempt)
	defer cancel()
	type result struct {
		index   int
		content domain.MetroContent
		err     error
	}
	results := make(chan result, len(endpoints))
	query := boundedRoutesQuery(area.bounds)
	for index, endpoint := range endpoints {
		go func(index int, endpoint string) {
			started := time.Now()
			content, err := fetchRouteQuery(ctx, client, endpoint, query, area.names)
			log.Printf("OSM bounded mirror %s took %s: %v", endpoint, time.Since(started).Round(time.Millisecond), err)
			results <- result{index: index, content: content, err: err}
		}(index, endpoint)
	}
	failures := make([]error, len(endpoints))
	completed := make([]bool, len(endpoints))
	for range endpoints {
		select {
		case <-ctx.Done():
			for range len(results) {
				ready := <-results
				if ready.err == nil {
					return ready.content, nil
				}
				completed[ready.index] = true
				failures[ready.index] = fmt.Errorf("Overpass bounds %s: %w", endpoints[ready.index], ready.err)
			}
			for i, endpoint := range endpoints {
				if !completed[i] {
					failures[i] = fmt.Errorf("Overpass bounds %s: %w", endpoint, ctx.Err())
				}
			}
			return domain.MetroContent{}, attemptErrors("запрос по границам", failures, ctx.Err())
		case result := <-results:
			if result.err == nil {
				return result.content, nil
			}
			completed[result.index] = true
			failures[result.index] = fmt.Errorf("Overpass bounds %s: %w", endpoints[result.index], result.err)
		}
	}
	return domain.MetroContent{}, attemptErrors("запрос по границам", failures, nil)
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
		discardQueryCache(ctx, query)
		return domain.MetroContent{}, fmt.Errorf("%w: %w", ErrCityRoutesInvalid, err)
	}
	if err := schema.Validate(); err != nil {
		discardQueryCache(ctx, query)
		return domain.MetroContent{}, fmt.Errorf("проверить схему города: %w", err)
	}
	if len(schema.Stations) >= 20 && len(schema.Lines) < 2 {
		discardQueryCache(ctx, query)
		return domain.MetroContent{}, errors.New("OSM вернул станции, но не вернул маршруты метро: схема выглядит как одна ошибочная линия")
	}
	return schema, nil
}

func queryCacheFile(ctx context.Context, query string) string {
	if fresh, _ := ctx.Value(freshOSMDataKey{}).(bool); fresh {
		return ""
	}
	directory := os.Getenv("OSM_CACHE_DIR")
	if directory == "" {
		directory, _ = ctx.Value(cityCacheDirectoryKey{}).(string)
	}
	if directory == "" {
		return ""
	}
	return filepath.Join(directory, fmt.Sprintf("%x.json", sha256.Sum256([]byte(query))))
}

func discardQueryCache(ctx context.Context, query string) {
	if path := queryCacheFile(ctx, query); path != "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			log.Printf("OSM invalid schema cache removal failed: %v", err)
		}
	}
}

func postOverpassQuery(ctx context.Context, client httpDoer, overpassURL, query string) ([]byte, error) {
	cacheFile := queryCacheFile(ctx, query)
	if cacheFile != "" {
		if info, err := os.Stat(cacheFile); err == nil && time.Since(info.ModTime()) < 24*time.Hour {
			if data, err := os.ReadFile(cacheFile); err == nil && validateOverpassResponse(data) == nil {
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
	if err != nil {
		return nil, err
	}
	if err := validateOverpassResponse(data); err != nil {
		return nil, err
	}
	if cacheFile != "" {
		if mkdirErr := os.MkdirAll(filepath.Dir(cacheFile), 0755); mkdirErr == nil {
			_ = os.WriteFile(cacheFile, data, 0600)
		}
	}
	return data, err
}

func findCityArea(ctx context.Context, client httpDoer, endpoint, name string) (int64, error) {
	area, err := locateCityArea(ctx, client, endpoint, name)
	if err == nil && area.id == 0 {
		return 0, fmt.Errorf("%w: город найден по координатам, административная область отсутствует", ErrCityAreaNotFound)
	}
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
		case "node":
			if isNamedCityArea && area.bounds != "" {
				return area, nil
			}
		}
	}
	return cityArea{}, fmt.Errorf("%w: «%s»", ErrCityAreaNotFound, name)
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
	failedHTTP := response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices
	limit := int64(maxImportResponse + 1)
	if failedHTTP {
		limit = 1024
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit))
	if failedHTTP {
		statusErr := fmt.Errorf("сервер вернул HTTP %d (Content-Type %q): %s", response.StatusCode, response.Header.Get("Content-Type"), responseExcerpt(data))
		if err != nil {
			return nil, errors.Join(statusErr, fmt.Errorf("прочитать ответ сервера: %w", err))
		}
		return nil, statusErr
	}
	if err != nil {
		return nil, fmt.Errorf("прочитать ответ сервера: %w", err)
	}
	if len(data) > maxImportResponse {
		return nil, errors.New("ответ сервера превышает 10 МБ")
	}
	data = bytes.TrimSpace(data)
	if !json.Valid(data) {
		return nil, fmt.Errorf("%w: ожидался JSON (Content-Type %q), получено: %s", ErrOSMResponseInvalid, response.Header.Get("Content-Type"), responseExcerpt(data))
	}
	return data, nil
}

var diagnosticHead = regexp.MustCompile(`(?is)<head\b[^>]*>.*?</head>`)
var diagnosticTag = regexp.MustCompile(`<[^>]+>`)

func responseExcerpt(data []byte) string {
	content := string(data)
	if strings.HasPrefix(strings.TrimSpace(content), "<") {
		content = diagnosticHead.ReplaceAllString(content, " ")
		content = html.UnescapeString(diagnosticTag.ReplaceAllString(content, " "))
	}
	text := []rune(strings.Join(strings.Fields(content), " "))
	if len(text) == 0 {
		return "пустой ответ"
	}
	if len(text) > 240 {
		return string(text[:240]) + "…"
	}
	return string(text)
}

func validateOverpassResponse(data []byte) error {
	var payload struct {
		Elements json.RawMessage `json:"elements"`
		Remark   string          `json:"remark"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return fmt.Errorf("%w: разобрать JSON Overpass: %v", ErrOSMResponseInvalid, err)
	}
	if strings.TrimSpace(payload.Remark) != "" {
		return fmt.Errorf("%w: %s", ErrOverpassRuntime, responseExcerpt([]byte(payload.Remark)))
	}
	elements := bytes.TrimSpace(payload.Elements)
	if len(elements) == 0 || elements[0] != '[' {
		return fmt.Errorf("%w: в JSON Overpass отсутствует массив elements", ErrOSMResponseInvalid)
	}
	return nil
}
