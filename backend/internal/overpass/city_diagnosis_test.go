package overpass

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCityPointUsesCoordinatesWithoutInventingArea(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint("server-failure=", fail), func(t *testing.T) {
			t.Setenv("OSM_CACHE_DIR", "")
			requests := 0
			client := cityResponseDoer(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/geocoder" {
					return cityHTTPResponse(200, `[{"osm_type":"node","osm_id":13707878,"category":"place","type":"city","name":"Copenhagen","boundingbox":["55.5267243","55.8467243","12.4100724","12.7300724"]}]`), nil
				}
				requests++
				if err := r.ParseForm(); err != nil {
					t.Error(err)
				}
				query := r.Form.Get("data")
				if strings.Contains(query, "area(") || !strings.Contains(query, "55.5267243,12.4100724,55.8467243,12.7300724") {
					t.Errorf("wrong city query: %s", query)
				}
				if fail {
					return cityHTTPResponse(502, "server busy"), nil
				}
				route := subwayRoute(90, "M1", 1, 2)
				route.Tags["network"] = "Takst Sjaelland"
				data, _ := json.Marshal(response{Elements: []element{stationNode(1, "A", 12.5, "1980"), stationNode(2, "B", 12.51, "1980"), route}})
				return cityHTTPResponse(200, string(data)), nil
			})
			content, err := fetchCityWithFallbacks(context.Background(), "Copenhagen", client, []string{"https://osm.test/geocoder"}, []string{"https://osm.test/interpreter"})
			if requests != 1 {
				t.Fatalf("unexpected attempts: %d", requests)
			}
			if fail {
				if err == nil || errors.Is(err, ErrCityAreaNotFound) || !strings.Contains(err.Error(), "HTTP 502") {
					t.Fatalf("wrong failure: %v", err)
				}
			} else if err != nil || len(content.Stations) != 2 {
				t.Fatalf("point city rejected: %+v %v", content, err)
			}
		})
	}
}

func TestCityPointRequiresValidBounds(t *testing.T) {
	for _, box := range []string{`[]`, `["NaN","56","12","13"]`, `["56","55","12","13"]`} {
		client := cityResponseDoer(func(*http.Request) (*http.Response, error) {
			return cityHTTPResponse(200, `[{"osm_type":"node","osm_id":1,"category":"place","type":"city","boundingbox":`+box+`}]`), nil
		})
		if _, err := locateCityArea(context.Background(), client, "https://osm.test/geocoder", "City"); !errors.Is(err, ErrCityAreaNotFound) {
			t.Fatalf("bad bounds accepted: %s %v", box, err)
		}
	}
}

func TestExplicitMetroRouteRecognizesTrainTaggedStop(t *testing.T) {
	a, b := stopNode(11, "Admiralty", 37), stopNode(12, "Admiralty", 37.0001)
	delete(a.Tags, "subway")
	delete(b.Tags, "subway")
	a.Tags["train"], b.Tags["train"] = "yes", "yes"
	area := stopArea(100, 11, 12)
	area.Tags["name"] = "Admiralty"
	elements := []element{a, b, area, stationNode(2, "Next", 37.01, "1990"), subwayRoute(90, "EAL", 11, 2), subwayRoute(91, "EAL", 2, 12)}
	data, err := json.Marshal(response{Elements: elements})
	if err != nil {
		t.Fatal(err)
	}
	content, err := parseCityRoutes(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(content.Stations) != 2 || len(content.Lines) != 1 || len(content.Lines[0].Edges) != 1 {
		t.Fatalf("wrong station graph: %+v", content)
	}
	if err := content.ValidateConnections(); err != nil {
		t.Fatal(err)
	}
	if stations := parseStations(elements[:3]); len(stations) != 0 {
		t.Fatalf("non-metro train stops admitted: %+v", stations)
	}
}

func TestInvalidSchemaCacheDoesNotMaskOtherMirrors(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("OSM_CACHE_DIR", directory)
	query := "same-query"
	file := queryCacheFile(context.Background(), query)
	if err := os.WriteFile(file, []byte(`{"elements":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	requests := 0
	client := cityResponseDoer(func(*http.Request) (*http.Response, error) {
		requests++
		data, _ := json.Marshal(response{Elements: []element{stationNode(1, "A", 37, "1980"), stationNode(2, "B", 37.01, "1980"), subwayRoute(90, "1", 1, 2)}})
		return cityHTTPResponse(200, string(data)), nil
	})
	if _, err := fetchRouteQuery(context.Background(), client, "https://osm.test/one", query, nil); !errors.Is(err, ErrNoStations) {
		t.Fatalf("bad cache not detected: %v", err)
	}
	if requests != 0 {
		t.Fatal("expected initial cache hit")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("invalid schema response left in shared cache")
	}
	content, err := fetchRouteQuery(context.Background(), client, "https://osm.test/two", query, nil)
	if err != nil || requests != 1 || len(content.Stations) != 2 {
		t.Fatalf("next mirror masked by cache: %+v %v requests=%d", content, err, requests)
	}
	if _, err := os.Stat(filepath.Join(directory, filepath.Base(file))); err != nil {
		t.Fatalf("healthy cache not restored: %v", err)
	}
}

func TestHTMLDiagnosticShowsBodyError(t *testing.T) {
	data := []byte(`<?xml version="1.0"?><html><head><meta name="description" content="` + strings.Repeat("x", 500) + `"></head><body><p>Error: runtime error: open64: No such file or directory</p></body></html>`)
	_, err := readAPIResponse(cityHTTPResponse(200, string(data)))
	if err == nil || !strings.Contains(err.Error(), "open64") || strings.Contains(err.Error(), "<head>") {
		t.Fatalf("body error hidden: %v", err)
	}
}
