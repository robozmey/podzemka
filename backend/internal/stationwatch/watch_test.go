package stationwatch

import (
	"context"
	"errors"
	"testing"

	"github.com/robozmey/podzemka/backend/internal/domain"
	"github.com/robozmey/podzemka/backend/internal/repository"
)

type memoryStore struct {
	cities  []domain.City
	schemas map[string]domain.MetroSchema
}

func (s memoryStore) ListCities(context.Context) ([]domain.City, error) {
	return s.cities, nil
}

func (s memoryStore) GetSchemaBySlug(_ context.Context, slug string) (domain.MetroSchema, error) {
	schema, ok := s.schemas[slug]
	if !ok {
		return domain.MetroSchema{}, repository.ErrNotFound
	}
	return schema, nil
}

func TestCheckOnceReportsOSMChangesAndSkipsMissingSchema(t *testing.T) {
	store := memoryStore{
		cities: []domain.City{
			{ID: 1, Name: "City", Slug: "city"},
			{ID: 2, Name: "No schema", Slug: "no-schema"},
		},
		schemas: map[string]domain.MetroSchema{
			"city": {
				City:     domain.City{ID: 1, Name: "City", Slug: "city"},
				Stations: []domain.Station{{ID: 1, Name: "Central"}, {ID: 2, Name: "Old Station"}},
			},
		},
	}
	fetch := func(_ context.Context, cityName string) (domain.MetroContent, error) {
		if cityName != "City" {
			t.Fatalf("fetch called for city without schema: %s", cityName)
		}
		return domain.MetroContent{
			Stations: []domain.Station{{ID: 1, Name: "Central"}, {ID: 3, Name: "New Station"}},
		}, nil
	}

	report, err := CheckOnce(context.Background(), store, fetch, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Cities) != 2 {
		t.Fatalf("city reports=%d, want 2", len(report.Cities))
	}
	city := report.Cities[0]
	if city.Status != "checked" || len(city.AppearedStations) != 1 || city.AppearedStations[0] != "New Station" {
		t.Fatalf("unexpected report for checked city: %+v", city)
	}
	if len(city.MissingStations) != 1 || city.MissingStations[0] != "Old Station" {
		t.Fatalf("missing stations=%v, want [Old Station]", city.MissingStations)
	}
	if report.Cities[1].Status != "skipped" || report.Cities[1].SkippedReason == "" {
		t.Fatalf("unexpected missing-schema result: %+v", report.Cities[1])
	}
}

func TestCheckOnceReportsPerCityFailuresAndContinues(t *testing.T) {
	store := memoryStore{
		cities: []domain.City{
			{ID: 1, Name: "Broken", Slug: "broken"},
			{ID: 2, Name: "Good", Slug: "good"},
		},
		schemas: map[string]domain.MetroSchema{
			"broken": {City: domain.City{ID: 1, Name: "Broken", Slug: "broken"}},
			"good":   {City: domain.City{ID: 2, Name: "Good", Slug: "good"}},
		},
	}
	fetch := func(_ context.Context, name string) (domain.MetroContent, error) {
		if name == "Broken" {
			return domain.MetroContent{}, errors.New("OSM unavailable")
		}
		return domain.MetroContent{Stations: []domain.Station{{ID: 1, Name: "Central"}}}, nil
	}

	report, err := CheckOnce(context.Background(), store, fetch, "")
	if err == nil {
		t.Fatal("expected error for failed city")
	}
	if len(report.Cities) != 2 || report.Cities[0].Status != "failed" || report.Cities[1].Status != "checked" {
		t.Fatalf("check did not continue after a city error: %+v", report.Cities)
	}
	if len(report.Errors) != 1 {
		t.Fatalf("report errors=%v, want one city error", report.Errors)
	}
}

func TestCheckOnceOnlySelectsByCityNameOrSlug(t *testing.T) {
	store := memoryStore{
		cities: []domain.City{
			{ID: 1, Name: "Казань", Slug: "kazan"},
			{ID: 2, Name: "Москва", Slug: "moscow"},
		},
		schemas: map[string]domain.MetroSchema{
			"kazan":  {City: domain.City{ID: 1, Name: "Казань", Slug: "kazan"}},
			"moscow": {City: domain.City{ID: 2, Name: "Москва", Slug: "moscow"}},
		},
	}
	for _, only := range []string{"kazan", "МОСКВА", " Казань "} {
		t.Run(only, func(t *testing.T) {
			fetchCount := 0
			report, err := CheckOnce(context.Background(), store, func(_ context.Context, name string) (domain.MetroContent, error) {
				fetchCount++
				return domain.MetroContent{Stations: []domain.Station{{ID: 1, Name: name}}}, nil
			}, only)
			if err != nil {
				t.Fatal(err)
			}
			if fetchCount != 1 || len(report.Cities) != 1 {
				t.Fatalf("fetches=%d, cities in report=%d; want 1 each", fetchCount, len(report.Cities))
			}
		})
	}
}

func TestCheckOnceOnlyUnknownCityIsReported(t *testing.T) {
	report, err := CheckOnce(context.Background(), memoryStore{}, func(context.Context, string) (domain.MetroContent, error) {
		t.Fatal("fetch should not run when city does not match")
		return domain.MetroContent{}, nil
	}, "unknown")
	if err == nil {
		t.Fatal("expected unknown city error")
	}
	if len(report.Errors) != 1 || len(report.Cities) != 0 {
		t.Fatalf("unexpected report for unknown city: %+v", report)
	}
}
