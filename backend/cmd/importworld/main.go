package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/robozmey/podzemka/backend/internal/domain"
	"github.com/robozmey/podzemka/backend/internal/importer"
	"github.com/robozmey/podzemka/backend/internal/overpass"
	"github.com/robozmey/podzemka/backend/internal/repository"
)

type city struct {
	Name string
	Slug string
}
type result struct {
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Status    string    `json:"status"`
	Stations  int       `json:"stations,omitempty"`
	Lines     int       `json:"lines,omitempty"`
	Error     string    `json:"error,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}
type report struct {
	Results map[string]result `json:"results"`
}
type repositoryAPI interface {
	CityExistsByName(context.Context, string) (bool, error)
	CityExists(context.Context, string) (bool, error)
	CreateSchema(context.Context, domain.MetroSchema) error
}
type runner struct {
	repo    repositoryAPI
	fetch   func(context.Context, string) (domain.MetroContent, error)
	prepare func(context.Context, string, domain.MetroContent) (domain.MetroContent, error)
}

func readCities(path, only string) ([]city, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var catalog struct {
		Systems []struct {
			Name string `json:"cityName"`
		} `json:"systems"`
	}
	if err = json.Unmarshal(data, &catalog); err != nil {
		return nil, err
	}
	if len(catalog.Systems) == 0 {
		return nil, fmt.Errorf("catalog systems is empty")
	}
	seen, slugs := map[string]bool{}, map[string]string{}
	var cities []city
	for i, s := range catalog.Systems {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			return nil, fmt.Errorf("systems[%d]: cityName is required", i)
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		slug := importer.CitySlug(name)
		if slug == "" {
			return nil, fmt.Errorf("cannot create slug for %q", name)
		}
		if old, ok := slugs[slug]; ok {
			return nil, fmt.Errorf("slug collision: %q and %q", old, name)
		}
		slugs[slug] = name
		if only != "" && !strings.EqualFold(name, strings.TrimSpace(only)) {
			continue
		}
		cities = append(cities, city{Name: name, Slug: slug})
	}
	if len(cities) == 0 {
		return nil, fmt.Errorf("no matching cities")
	}
	return cities, nil
}

func (r runner) exists(ctx context.Context, c city) (bool, error) {
	exists, err := r.repo.CityExistsByName(ctx, c.Name)
	if err != nil || exists {
		return exists, err
	}
	return r.repo.CityExists(ctx, c.Slug)
}

func (r runner) process(ctx context.Context, c city) (out result) {
	out = result{Name: c.Name, Slug: c.Slug, Status: "failed", UpdatedAt: time.Now().UTC()}
	fail := func(err error) result { out.Error = err.Error(); return out }
	if r.repo != nil {
		exists, err := r.exists(ctx, c)
		if err != nil {
			return fail(err)
		}
		if exists {
			out.Status = "skipped"
			return out
		}
	}
	content, err := r.fetch(ctx, c.Name)
	if err != nil {
		return fail(err)
	}
	content, err = r.prepare(ctx, c.Name, content)
	if err != nil {
		return fail(err)
	}
	out.Stations, out.Lines = len(content.Stations), len(content.Lines)
	if r.repo == nil {
		out.Status = "prepared"
		return out
	}
	exists, err := r.exists(ctx, c)
	if err != nil {
		return fail(err)
	}
	if exists {
		out.Status = "skipped"
		return out
	}
	schema := domain.MetroSchema{City: domain.City{Name: c.Name, Slug: c.Slug}, Stations: content.Stations, Lines: content.Lines}
	if err = r.repo.CreateSchema(ctx, schema); errors.Is(err, repository.ErrCityAlreadyExists) {
		out.Status = "skipped"
		return out
	} else if err != nil {
		return fail(err)
	}
	out.Status = "imported"
	return out
}

func loadReport(path string) (report, error) {
	out := report{Results: map[string]result{}}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(data, &out); err != nil {
		return out, err
	}
	if out.Results == nil {
		out.Results = map[string]result{}
	}
	return out, nil
}

func saveReport(path string, out report) error {
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".importworld-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func run() error {
	input := flag.String("file", "data/metro-systems.wikidata.json", "curated catalog")
	dry := flag.Bool("dry-run", false, "fetch and validate without opening the database")
	only := flag.String("only", "", "one exact cityName")
	reportPath := flag.String("report", "tmp/importworld-report.json", "progress and errors")
	retry := flag.Bool("retry-failed", false, "process only failed cities from this report")
	timeout := flag.Duration("timeout", 180*time.Second, "timeout per city")
	pause := flag.Duration("pause", 2*time.Second, "pause between cities")
	flag.Parse()
	if *timeout <= 0 || *pause < 0 {
		return fmt.Errorf("invalid timeout or pause")
	}
	inputPath, err := filepath.Abs(*input)
	if err != nil {
		return err
	}
	outputPath, err := filepath.Abs(*reportPath)
	if err != nil {
		return err
	}
	if strings.EqualFold(inputPath, outputPath) {
		return fmt.Errorf("report must not overwrite the catalog")
	}
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return err
	}
	cities, err := readCities(*input, *only)
	if err != nil {
		return err
	}
	progress, err := loadReport(*reportPath)
	if err != nil {
		return err
	}
	if *retry {
		filtered := cities[:0]
		for _, c := range cities {
			if progress.Results[strings.ToLower(c.Name)].Status == "failed" {
				filtered = append(filtered, c)
			}
		}
		cities = filtered
		if len(cities) == 0 {
			return fmt.Errorf("no failed cities to retry")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	r := runner{fetch: overpass.FetchCity, prepare: importer.Prepare}
	if !*dry {
		openCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		db, err := repository.OpenPostgres(openCtx)
		cancel()
		if err != nil {
			return err
		}
		defer db.Close()
		r.repo = repository.NewPostgresRepository(db)
	}
	failures := 0
	for i, c := range cities {
		if err := ctx.Err(); err != nil {
			return err
		}
		cityCtx, cancel := context.WithTimeout(ctx, *timeout)
		out := r.process(cityCtx, c)
		cancel()
		progress.Results[strings.ToLower(c.Name)] = out
		if err := saveReport(*reportPath, progress); err != nil {
			return err
		}
		log.Printf("%d/%d %s: %s (%d stations, %d lines) %s", i+1, len(cities), c.Name, out.Status, out.Stations, out.Lines, out.Error)
		if out.Status == "failed" {
			failures++
		}
		if i+1 < len(cities) {
			timer := time.NewTimer(*pause)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	if failures > 0 {
		return fmt.Errorf("%d cities failed; see %s", failures, *reportPath)
	}
	return nil
}
func main() {
	if err := run(); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
