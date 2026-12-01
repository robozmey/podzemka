package overpass

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func mixedNetworkPayload(t *testing.T) []byte {
	t.Helper()
	u1 := subwayRoute(90, "U1", 1, 2, 3)
	u1.Members = append(u1.Members[:1], append([]relationMember{{Type: "way", Ref: 88}}, u1.Members[1:]...)...)
	u2 := subwayRoute(91, "U2", 1, 3)
	train := subwayRoute(92, "S1", 1, 3)
	train.Tags["route"] = "train"
	tram := subwayRoute(93, "M5", 1, 3)
	tram.Tags["route"] = "tram"
	elements := []element{stationNode(1, "A", 37, "1978"), stationNode(2, "B", 37.01, "1980"), stationNode(3, "C", 37.02, "1982"), {Type: "way", ID: 88, Nodes: []int64{1, 999, 998, 2}}, u1, u2, train, tram}
	data, err := json.Marshal(response{Elements: elements})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestUploadedRoutesDoNotMixTransportNetworks(t *testing.T) {
	data := mixedNetworkPayload(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		query := r.Form.Get("data")
		if !strings.Contains(query, `relation["route"="subway"]`) || strings.Contains(query, "light_rail") || strings.Contains(query, "monorail") {
			t.Errorf("network scope widened: %s", query)
		}
		_, _ = w.Write(data)
	}))
	defer server.Close()
	t.Setenv("OVERPASS_URL", server.URL)
	t.Setenv("OSM_CACHE_DIR", t.TempDir())
	input, _ := matchingFixture()
	input.Stations[0].Year = 1978
	input.Lines[0].Stations = []int{1, 3, 2}
	got, err := EnrichContentEdges(context.Background(), "Berlin", input)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != 1 || got.Lines[0].Ref != "U1" || len(got.Lines[0].Edges) != 2 {
		t.Fatalf("wrong network: %+v", got.Lines)
	}
	for _, edge := range got.Lines[0].Edges {
		if edge == [2]int{1, 3} {
			t.Fatal("fabricated edge from file order or another line")
		}
	}
	if got.Stations[0].Year != 1978 || len(got.Stations) != 3 {
		t.Fatal("metadata changed")
	}
	routed, err := parseUploadedRoutes(data)
	if err != nil || len(routed.Lines) != 2 {
		t.Fatalf("non-subway mode retained: %+v %v", routed.Lines, err)
	}
}

func TestUploadedRoutesRejectNonSubwayAndPartialResponses(t *testing.T) {
	for _, data := range []string{
		`{"elements":[{"type":"relation","id":1,"tags":{"route":"tram","ref":"U1"}}]}`,
		`{"remark":"runtime error: timeout","elements":[]}`,
	} {
		if _, err := parseUploadedRoutes([]byte(data)); err == nil {
			t.Fatal("accepted non-subway or incomplete response")
		}
	}
}
