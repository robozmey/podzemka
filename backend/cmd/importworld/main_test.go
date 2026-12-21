package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/robozmey/podzemka/backend/internal/domain"
	"github.com/robozmey/podzemka/backend/internal/importer"
	"github.com/robozmey/podzemka/backend/internal/repository"
)

func TestReadCities(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	data := `{"systems":[{"cityName":" Moscow "},{"cityName":"moscow"},{"cityName":"Dubai"}],"review":[{"cityName":"Ignore"}]}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	cities, err := readCities(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(cities) != 2 || cities[0].Name != "Moscow" || cities[1].Slug != "dubai" {
		t.Fatalf("bad cities: %+v", cities)
	}
	only, err := readCities(path, "DUBAI")
	if err != nil || len(only) != 1 || only[0].Name != "Dubai" {
		t.Fatalf("only filter: %+v %v", only, err)
	}
	if _, err = readCities(path, "missing"); err == nil {
		t.Fatal("missing filter accepted")
	}
	for _, invalid := range []string{`{}`, `{"systems":[{}]}`, `{`} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = readCities(path, ""); err == nil {
			t.Fatal("invalid catalog accepted")
		}
	}
}

type fakeRepo struct {
	exists    bool
	createErr error
	saves     int
	checks    int
}

func (r *fakeRepo) CityExistsByName(context.Context, string) (bool, error) {
	r.checks++
	return r.exists, nil
}
func (r *fakeRepo) CityExists(context.Context, string) (bool, error) { return false, nil }
func (r *fakeRepo) CreateSchema(context.Context, domain.MetroSchema) error {
	r.saves++
	return r.createErr
}
func validContent() domain.MetroContent {
	return domain.MetroContent{Stations: []domain.Station{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}}, Lines: []domain.MetroLine{{ID: 1, Name: "Line", Color: "#123456", Stations: []int{1, 2}, Edges: [][2]int{{1, 2}}}}}
}
func TestProcess(t *testing.T) {
	for _, tc := range []struct {
		name     string
		repo     *fakeRepo
		fetchErr error
		invalid  bool
		status   string
		fetched  bool
		saves    int
	}{
		{name: "dry run", status: "prepared", fetched: true},
		{name: "existing", repo: &fakeRepo{exists: true}, status: "skipped"},
		{name: "create", repo: &fakeRepo{}, status: "imported", fetched: true, saves: 1},
		{name: "concurrent create", repo: &fakeRepo{createErr: repository.ErrCityAlreadyExists}, status: "skipped", fetched: true, saves: 1},
		{name: "fetch error", repo: &fakeRepo{}, fetchErr: errors.New("offline"), status: "failed", fetched: true},
		{name: "invalid schema", repo: &fakeRepo{}, invalid: true, status: "failed", fetched: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fetched := false
			r := runner{prepare: importer.Prepare, fetch: func(context.Context, string) (domain.MetroContent, error) {
				fetched = true
				c := validContent()
				if tc.invalid {
					c.Lines = nil
				}
				return c, tc.fetchErr
			}}
			if tc.repo != nil {
				r.repo = tc.repo
			}
			got := r.process(context.Background(), city{Name: "City", Slug: "city"})
			if got.Status != tc.status || fetched != tc.fetched {
				t.Fatalf("unexpected: %+v fetched=%v", got, fetched)
			}
			if tc.repo != nil && tc.repo.saves != tc.saves {
				t.Fatalf("unexpected saves: %d", tc.repo.saves)
			}
			if got.Status == "failed" && got.Error == "" {
				t.Fatal("missing failure reason")
			}
		})
	}
}
func TestReportRetainsOtherCities(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	out := report{Results: map[string]result{"one": {Name: "One", Status: "failed"}, "two": {Name: "Two", Status: "imported"}}}
	if err := saveReport(path, out); err != nil {
		t.Fatal(err)
	}
	got, err := loadReport(path)
	if err != nil {
		t.Fatal(err)
	}
	got.Results["one"] = result{Name: "One", Status: "prepared"}
	if err = saveReport(path, got); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var after report
	if err = json.Unmarshal(data, &after); err != nil {
		t.Fatal(err)
	}
	if after.Results["two"].Status != "imported" || after.Results["one"].Status != "prepared" {
		t.Fatalf("bad report: %+v", after)
	}
}
