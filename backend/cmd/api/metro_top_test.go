package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func TestMetroTopHTTP(t *testing.T) {
	maximum := 30
	zero := 0
	for _, tc := range []struct {
		name, query string
		err         error
		status      int
		options     domain.MetroTopOptions
	}{
		{name: "defaults", status: 200, options: domain.MetroTopOptions{Sort: "stations", Limit: 50}},
		{name: "search", query: "?search=%20Alpha%20", status: 200, options: domain.MetroTopOptions{Sort: "stations", Search: "Alpha", Limit: 50}},
		{name: "ascending stations", query: "?sort=stations&direction=asc", status: 200, options: domain.MetroTopOptions{Sort: "stations", Direction: "asc", Limit: 50}},
		{name: "descending names", query: "?sort=name&direction=desc", status: 200, options: domain.MetroTopOptions{Sort: "name", Direction: "desc", Limit: 50}},
		{name: "invalid direction", query: "?direction=wrong", status: 400},
		{name: "empty direction", query: "?direction=", status: 400},
		{name: "maximum only", query: "?max_stations=30", status: 200, options: domain.MetroTopOptions{Sort: "stations", Limit: 50, MaxStations: &maximum}},
		{name: "range", query: "?min_stations=20&max_stations=30", status: 200, options: domain.MetroTopOptions{Sort: "stations", Limit: 50, MinStations: 20, MaxStations: &maximum}},
		{name: "zero maximum", query: "?max_stations=0", status: 200, options: domain.MetroTopOptions{Sort: "stations", Limit: 50, MaxStations: &zero}},
		{name: "inverted range", query: "?min_stations=31&max_stations=30", status: 400},
		{name: "negative maximum", query: "?max_stations=-1", status: 400},
		{name: "invalid maximum", query: "?max_stations=abc", status: 400},
		{name: "empty maximum", query: "?max_stations=", status: 400},
		{name: "parameters", query: "?sort=lines&min_stations=20&limit=2&offset=4", status: 200, options: domain.MetroTopOptions{Sort: "lines", MinStations: 20, Limit: 2, Offset: 4}},
		{name: "names", query: "?sort=name", status: 200, options: domain.MetroTopOptions{Sort: "name", Limit: 50}},
		{name: "invalid sort", query: "?sort=unknown", status: 400},
		{name: "zero limit", query: "?limit=0", status: 400},
		{name: "large limit", query: "?limit=101", status: 400},
		{name: "negative offset", query: "?offset=-1", status: 400},
		{name: "negative filter", query: "?min_stations=-1", status: 400},
		{name: "noninteger", query: "?limit=abc", status: 400},
		{name: "empty parameter", query: "?offset=", status: 400},
		{name: "database failure", err: errors.New("private database details"), status: 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeRepository{listErr: tc.err, topResult: domain.MetroTopResult{Items: []domain.MetroTopItem{}, Total: 9, Limit: tc.options.Limit, Offset: tc.options.Offset}}
			response := httptest.NewRecorder()
			application{repo: repo}.metroTopHandler(response, httptest.NewRequest("GET", "/api/metro/top"+tc.query, nil))
			if response.Code != tc.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if strings.Contains(response.Body.String(), "private database details") {
				t.Fatal("database details leaked")
			}
			if tc.status == 200 {
				if !reflect.DeepEqual(repo.topOptions, tc.options) {
					t.Fatalf("options=%+v want=%+v", repo.topOptions, tc.options)
				}
				var result domain.MetroTopResult
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if result.Total != 9 || result.Items == nil || result.Limit != tc.options.Limit || result.Offset != tc.options.Offset {
					t.Fatalf("unexpected result: %+v", result)
				}
			}
			if tc.status == 400 && repo.topOptions.Sort != "" {
				t.Fatal("invalid request reached repository")
			}
		})
	}
}
