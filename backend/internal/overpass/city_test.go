package overpass

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchCityUsesOSMAreaAndKeepsCoordinates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			if r.URL.Query().Get("q") != "Казань" {
				t.Errorf("Nominatim query = %q", r.URL.Query().Get("q"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[{"osm_type":"relation","osm_id":1234,"category":"boundary","type":"administrative","address":{"country":"Россия"}}]`)
		case "/interpreter":
			if err := r.ParseForm(); err != nil {
				t.Errorf("parse Overpass form: %v", err)
			}
			query := r.Form.Get("data")
			w.Header().Set("Content-Type", "application/json")
			for _, required := range []string{
				"area(3600001234)",
				"[out:json][timeout:60]",
				`["station"="subway"]`,
				`["railway"="station"]`,
				`["subway"="yes"]`,
				`["construction"!~".*"]`,
				`["proposed"!~".*"]`,
				`["disused"!~".*"]`,
				`["abandoned"!~".*"]`,
				`relation(br.routes)["type"="route_master"]["route_master"="subway"]->.masters;`,
				`node(r.routes)->.routeNodes;`,
				`relation(bn.stationNodes)["public_transport"="stop_area"]->.stopAreas;`,
				`node(r.stopAreas)["railway"="station"]->.areaStations;`,
				`(.stations; .routes; .masters; .routeNodes; .routeWays; .wayStops; .stopAreas; .areaStations; .nearbyStations;);`,
			} {
				if !strings.Contains(query, required) {
					t.Errorf("station query missing %q", required)
				}
			}
			_, _ = io.WriteString(w, `{"elements":[{"type":"node","id":1,"lat":55.75,"lon":49.12,"tags":{"station":"subway","railway":"station","subway":"yes","name":"Кремлёвская","colour":"red","start_date":"1860"}},{"type":"node","id":2,"lat":55.751,"lon":49.121,"tags":{"station":"subway","railway":"station","subway":"yes","name":"Площадь Тукая","colour":"red"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	content, err := fetchCity(context.Background(), "Казань", server.Client(), server.URL+"/search", server.URL+"/interpreter")
	if err != nil {
		t.Fatalf("fetchCity: %v", err)
	}
	if len(content.Stations) != 2 || len(content.Lines) != 1 {
		t.Fatalf("unexpected result: %d stations, %d lines", len(content.Stations), len(content.Lines))
	}
	station := content.Stations[0]
	if station.Name != "Кремлёвская" || station.Latitude == nil || *station.Latitude != 55.75 || station.Longitude == nil || *station.Longitude != 49.12 {
		t.Fatalf("unexpected station: %+v", station)
	}
	if station.Year != 1860 {
		t.Fatalf("station year=%d, want 1860", station.Year)
	}
	if got := content.Lines[0].Stations; len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("station order=%v, want [1 2] from nearest-neighbor order", got)
	}
}

func TestFindCityAreaAcceptsNominatimCityResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"osm_type":"relation","osm_id":987,"category":"place","type":"city","address":{"country":"Россия"}}]`)
	}))
	defer server.Close()

	areaID, err := findCityArea(context.Background(), server.Client(), server.URL, "Новосибирск")
	if err != nil {
		t.Fatalf("findCityArea: %v", err)
	}
	if areaID != 3_600_000_987 {
		t.Fatalf("area ID=%d, want %d", areaID, 3_600_000_987)
	}
}

func TestFetchCityUsesBoundsWhenAreaRequestFails(t *testing.T) {
	forward := subwayRoute(20, "1", 1, 2, 3)
	reverse := subwayRoute(21, "1", 3, 5, 1)
	forward.Tags["network"], reverse.Tags["network"] = "Metro de São Bento", "São Bento Metro"
	forward.Tags["network:wikidata"], reverse.Tags["network:wikidata"] = "Q123", "Q123"
	neighbor := subwayRoute(22, "1", 6, 7)
	neighbor.Tags["network"], neighbor.Tags["network:wikidata"] = "Metro de Bento", "Q456"
	elements := []element{
		stationNode(1, "A", 37, "1980"), stationNode(2, "B", 37.01, "1980"),
		stationNode(3, "C", 37.2, "1980"), stationNode(5, "B", 37.0101, "1980"),
		stationNode(6, "D", 37.03, "1980"), stationNode(7, "E", 37.04, "1980"),
		forward, reverse, neighbor,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search" {
			if r.URL.Query().Get("namedetails") != "1" {
				t.Error("geocoder request must ask for local names")
			}
			_, _ = io.WriteString(w, `[{"osm_type":"relation","osm_id":42,"category":"boundary","type":"administrative","name":"Сан-Бенту","namedetails":{"name:pt":"São Bento"},"boundingbox":["54.9","55.1","36.9","37.1"]}]`)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		query := r.Form.Get("data")
		if strings.Contains(query, "area(3600000042)") {
			http.Error(w, "gateway timeout", http.StatusGatewayTimeout)
			return
		}
		if !strings.Contains(query, "54.9000000,36.9000000,55.1000000,37.1000000") {
			t.Errorf("unexpected fallback query: %s", query)
		}
		_ = json.NewEncoder(w).Encode(response{Elements: elements})
	}))
	defer server.Close()
	t.Setenv("OSM_CACHE_DIR", "")
	content, err := fetchCityWithFallbacks(context.Background(), "Сан-Бенту", server.Client(), []string{server.URL + "/search"}, []string{server.URL + "/interpreter"})
	if err != nil {
		t.Fatal(err)
	}
	if len(content.Stations) != 3 || len(content.Lines) != 1 || len(content.Lines[0].Edges) != 2 {
		t.Fatalf("expected a bounded result with a single station per stop, got %+v", content)
	}
	for _, station := range content.Stations {
		if station.Name == "C" && *station.Longitude > 37.1 {
			return
		}
	}
	t.Fatal("selected route was cut at the bounding box")
}

func TestFetchCityFallsBackToNextOSMEndpoints(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/nominatim-primary", "/overpass-primary":
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
		case "/nominatim-secondary":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `[{"osm_type":"relation","osm_id":42,"category":"boundary","type":"administrative","address":{"country":"Россия"}}]`)
		case "/overpass-secondary":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"elements":[{"type":"node","id":1,"lat":55.75,"lon":49.12,"tags":{"station":"subway","railway":"station","subway":"yes","name":"A","colour":"red"}},{"type":"node","id":2,"lat":55.76,"lon":49.13,"tags":{"station":"subway","railway":"station","subway":"yes","name":"B","colour":"red"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	content, err := fetchCityWithFallbacks(
		context.Background(),
		"Казань",
		server.Client(),
		[]string{server.URL + "/nominatim-primary", server.URL + "/nominatim-secondary"},
		[]string{server.URL + "/overpass-primary", server.URL + "/overpass-secondary"},
	)
	if err != nil {
		t.Fatalf("fetchCityWithFallbacks: %v", err)
	}
	if len(content.Stations) != 2 || len(content.Lines) != 1 {
		t.Fatalf("fallback result: %d stations, %d lines", len(content.Stations), len(content.Lines))
	}
}
