package overpass

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type cityResponseDoer func(*http.Request) (*http.Response, error)

func (f cityResponseDoer) Do(r *http.Request) (*http.Response, error) { return f(r) }

func cityHTTPResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"text/plain"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestReadAPIResponseDistinguishesServerResponses(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
		want string
	}{
		{"HTML success", 200, "<html>Gateway error</html>", "Gateway error"},
		{"empty success", 200, "", "пустой ответ"},
		{"truncated JSON", 200, `{"elements":`, "ожидался JSON"},
		{"HTTP error with explanation", 504, "<html>query timed out</html>", "HTTP 504"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := readAPIResponse(cityHTTPResponse(tc.code, tc.body))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.code == 200 && !errors.Is(err, ErrOSMResponseInvalid) {
				t.Fatalf("missing response error type: %v", err)
			}
			if errors.Is(err, ErrCityRoutesInvalid) {
				t.Fatal("server response treated as invalid metro schema")
			}
		})
	}
	if _, err := readAPIResponse(cityHTTPResponse(200, `{"elements":[]}`)); err != nil {
		t.Fatal(err)
	}
	_, err := readAPIResponse(cityHTTPResponse(502, strings.Repeat("x", 5000)))
	if err == nil || len(err.Error()) > 600 {
		t.Fatalf("unbounded diagnostic: %v", err)
	}
}

func TestOverpassRejectsBadResponsesBeforeParsingAndCaching(t *testing.T) {
	for _, body := range []string{
		"<html>upstream unavailable</html>",
		`{"remark":"runtime error: timeout","elements":[{"type":"node","id":1}]}`,
		`{}`, `null`, `[]`, `{"elements":null}`, `{"elements":{}}`,
	} {
		t.Run(body, func(t *testing.T) {
			directory := t.TempDir()
			t.Setenv("OSM_CACHE_DIR", directory)
			client := cityResponseDoer(func(*http.Request) (*http.Response, error) { return cityHTTPResponse(200, body), nil })
			_, err := fetchRouteQuery(context.Background(), client, "https://osm.test/interpreter", "query", nil)
			if err == nil {
				t.Fatal("bad response accepted")
			}
			if errors.Is(err, ErrCityRoutesInvalid) {
				t.Fatalf("server failure misclassified as schema error: %v", err)
			}
			if strings.Contains(body, "remark") && !errors.Is(err, ErrOverpassRuntime) {
				t.Fatalf("missing runtime error: %v", err)
			}
			files, err := os.ReadDir(directory)
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 0 {
				t.Fatal("bad response cached")
			}
		})
	}
}

func TestInvalidCachedResponseIsRefetched(t *testing.T) {
	for _, cached := range []string{`{"remark":"runtime error","elements":[]}`, `{}`, `{"elements":null}`, "<html>error</html>"} {
		t.Run(cached, func(t *testing.T) {
			directory := t.TempDir()
			t.Setenv("OSM_CACHE_DIR", directory)
			file := filepath.Join(directory, fmt.Sprintf("%x.json", sha256.Sum256([]byte("query"))))
			if err := os.WriteFile(file, []byte(cached), 0600); err != nil {
				t.Fatal(err)
			}
			requests := 0
			client := cityResponseDoer(func(*http.Request) (*http.Response, error) {
				requests++
				return cityHTTPResponse(200, `{"elements":[]}`), nil
			})
			for i := 0; i < 2; i++ {
				if _, err := postOverpassQuery(context.Background(), client, "https://osm.test/interpreter", "query"); err != nil {
					t.Fatal(err)
				}
			}
			if requests != 1 {
				t.Fatalf("expected one refresh followed by cache hit; requests=%d", requests)
			}
		})
	}
}

func TestCityFailureKeepsSchemaAndAllEndpointErrors(t *testing.T) {
	t.Setenv("OSM_CACHE_DIR", "")
	client := cityResponseDoer(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/geocoder":
			return cityHTTPResponse(200, `[{"osm_type":"relation","osm_id":42,"category":"boundary","type":"administrative"}]`), nil
		case "/schema":
			return cityHTTPResponse(200, `{"elements":[]}`), nil
		case "/html":
			return cityHTTPResponse(200, "<html>upstream failure</html>"), nil
		default:
			return cityHTTPResponse(504, "gateway timeout"), nil
		}
	})
	_, err := fetchCityWithFallbacks(context.Background(), "City", client, []string{"https://osm.test/geocoder"}, []string{"https://osm.test/schema", "https://osm.test/html", "https://osm.test/http"})
	if !errors.Is(err, ErrCityRoutesInvalid) || !errors.Is(err, ErrNoStations) || !errors.Is(err, ErrOSMResponseInvalid) {
		t.Fatalf("lost error types: %v", err)
	}
	for _, want := range []string{"/schema", "/html", "/http", "HTTP 504", "upstream failure"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("lost %s: %v", want, err)
		}
	}
}

func TestGeocoderFailureKeepsAllEndpoints(t *testing.T) {
	client := cityResponseDoer(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/unavailable" {
			return cityHTTPResponse(503, "maintenance"), nil
		}
		return cityHTTPResponse(200, `[]`), nil
	})
	_, err := fetchCityWithFallbacks(context.Background(), "City", client, []string{"https://osm.test/unavailable", "https://osm.test/missing"}, nil)
	if !errors.Is(err, ErrCityAreaNotFound) || !strings.Contains(err.Error(), "HTTP 503") || !strings.Contains(err.Error(), "/missing") {
		t.Fatalf("geocoder failures lost: %v", err)
	}
}

func TestAreaMirrorsHaveFullAttemptTimeoutAfterBoundsFailure(t *testing.T) {
	t.Setenv("OSM_CACHE_DIR", "")
	var areaRequests, boundedRequests atomic.Int32
	client := cityResponseDoer(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/geocoder" {
			return cityHTTPResponse(200, `[{"osm_type":"relation","osm_id":42,"category":"boundary","type":"administrative","boundingbox":["54","56","36","38"]}]`), nil
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if strings.Contains(r.Form.Get("data"), "area(") {
			areaRequests.Add(1)
			deadline, ok := r.Context().Deadline()
			if !ok || time.Until(deadline) < 90*time.Second {
				t.Errorf("area attempt truncated: deadline=%v", deadline)
			}
		} else {
			boundedRequests.Add(1)
		}
		return cityHTTPResponse(502, "upstream failure"), nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	_, err := fetchCityWithFallbacks(ctx, "City", client, []string{"https://osm.test/geocoder"}, []string{"https://osm.test/one", "https://osm.test/two"})
	if err == nil || areaRequests.Load() != 2 || boundedRequests.Load() != 2 {
		t.Fatalf("attempts missing: area=%d bounded=%d err=%v", areaRequests.Load(), boundedRequests.Load(), err)
	}
	for _, stage := range []string{"Overpass bounds https://osm.test/one", "Overpass bounds https://osm.test/two", "Overpass area https://osm.test/one", "Overpass area https://osm.test/two"} {
		if !strings.Contains(err.Error(), stage) {
			t.Fatalf("lost attempt %s: %v", stage, err)
		}
	}
}

func TestBoundedDeadlineKeepsEarlierSchemaError(t *testing.T) {
	t.Setenv("OSM_CACHE_DIR", "")
	client := cityResponseDoer(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/schema" {
			return cityHTTPResponse(200, `{"elements":[]}`), nil
		}
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := fetchBoundedMirrors(ctx, client, []string{"https://osm.test/schema", "https://osm.test/stalled"}, cityArea{bounds: "54,36,56,38", names: []string{"City"}})
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrCityRoutesInvalid) || !strings.Contains(err.Error(), "/stalled") {
		t.Fatalf("deadline lost diagnostics: %v", err)
	}
}

func TestHTMLMirrorDoesNotPreventHealthyFallback(t *testing.T) {
	t.Setenv("OSM_CACHE_DIR", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/geocoder" {
			_, _ = io.WriteString(w, `[{"osm_type":"relation","osm_id":42,"category":"boundary","type":"administrative"}]`)
			return
		}
		if r.URL.Path == "/html" {
			_, _ = io.WriteString(w, "<html>failure</html>")
			return
		}
		_, _ = io.WriteString(w, `{"elements":[{"type":"node","id":1,"lat":55,"lon":37,"tags":{"railway":"station","station":"subway","name":"A"}},{"type":"node","id":2,"lat":55.01,"lon":37.01,"tags":{"railway":"station","station":"subway","name":"B"}}]}`)
	}))
	defer server.Close()
	content, err := fetchCityWithFallbacks(context.Background(), "City", server.Client(), []string{server.URL + "/geocoder"}, []string{server.URL + "/html", server.URL + "/healthy"})
	if err != nil || len(content.Stations) != 2 {
		t.Fatalf("healthy fallback failed: %+v %v", content, err)
	}
}
