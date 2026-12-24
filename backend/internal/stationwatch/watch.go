package stationwatch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/robozmey/podzemka/backend/internal/domain"
	"github.com/robozmey/podzemka/backend/internal/repository"
)

type Store interface {
	ListCities(context.Context) ([]domain.City, error)
	GetSchemaBySlug(context.Context, string) (domain.MetroSchema, error)
}

type FetchCityFunc func(context.Context, string) (domain.MetroContent, error)

type CheckReport struct {
	CheckedAt time.Time    `json:"checkedAt"`
	Cities    []CityReport `json:"cities"`
	Errors    []string     `json:"errors,omitempty"`
}

type CityReport struct {
	Name             string   `json:"name"`
	Slug             string   `json:"slug"`
	Status           string   `json:"status"`
	OSMStationCount  int      `json:"osmStationCount,omitempty"`
	AppearedStations []string `json:"appearedStations,omitempty"`
	MissingStations  []string `json:"missingStations,omitempty"`
	SkippedReason    string   `json:"skippedReason,omitempty"`
	Error            string   `json:"error,omitempty"`
}

func CheckOnce(ctx context.Context, store Store, fetch FetchCityFunc, only string) (CheckReport, error) {
	report := CheckReport{
		CheckedAt: time.Now().UTC(),
		Cities:    make([]CityReport, 0),
	}
	cities, err := store.ListCities(ctx)
	if err != nil {
		failure := fmt.Errorf("list cities for station check: %w", err)
		report.Errors = append(report.Errors, failure.Error())
		return report, failure
	}
	if strings.TrimSpace(only) != "" {
		cities, err = selectCity(cities, only)
		if err != nil {
			report.Errors = append(report.Errors, err.Error())
			return report, err
		}
	}

	var failures []error
	for _, city := range cities {
		result := CityReport{Name: city.Name, Slug: city.Slug, Status: "failed"}
		schema, err := store.GetSchemaBySlug(ctx, city.Slug)
		if errors.Is(err, repository.ErrNotFound) {
			result.Status = "skipped"
			result.SkippedReason = "saved metro schema not found"
			report.Cities = append(report.Cities, result)
			continue
		}
		if err != nil {
			result.Error = fmt.Sprintf("read saved schema: %v", err)
			failures = append(failures, fmt.Errorf("%s: %s", city.Name, result.Error))
			report.Cities = append(report.Cities, result)
			continue
		}

		cityCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		osm, err := fetch(cityCtx, city.Name)
		cancel()
		if err != nil {
			result.Error = fmt.Sprintf("fetch OSM stations: %v", err)
			failures = append(failures, fmt.Errorf("%s: %s", city.Name, result.Error))
			report.Cities = append(report.Cities, result)
			continue
		}

		result.Status = "checked"
		result.OSMStationCount = len(osm.Stations)
		for _, change := range Compare(schema.Stations, osm.Stations) {
			switch change.Kind {
			case StationAppeared:
				result.AppearedStations = append(result.AppearedStations, change.Station.Name)
			case StationMissing:
				result.MissingStations = append(result.MissingStations, change.Station.Name)
			}
		}
		report.Cities = append(report.Cities, result)
	}

	for _, failure := range failures {
		report.Errors = append(report.Errors, failure.Error())
	}
	return report, errors.Join(failures...)
}

func selectCity(cities []domain.City, only string) ([]domain.City, error) {
	only = strings.TrimSpace(only)
	matches := make([]domain.City, 0, 1)
	for _, city := range cities {
		if strings.EqualFold(city.Name, only) || strings.EqualFold(city.Slug, only) {
			matches = append(matches, city)
		}
	}
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("city %q not found", only)
	case 1:
		return matches, nil
	default:
		return nil, fmt.Errorf("city selector %q matches multiple cities", only)
	}
}
