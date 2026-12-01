package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/robozmey/podzemka/backend/internal/domain"
	"github.com/robozmey/podzemka/backend/internal/importer"
	"github.com/robozmey/podzemka/backend/internal/repository"
)

type item struct {
	file   string
	schema domain.MetroSchema
	hash   string
}
type result struct {
	File                  string `json:"file"`
	Slug                  string `json:"slug"`
	Status                string `json:"status"`
	Error                 string `json:"error,omitempty"`
	Stations              int    `json:"stations,omitempty"`
	Lines                 int    `json:"lines,omitempty"`
	UnconnectedStationIDs []int  `json:"unconnectedStationIds,omitempty"`
}
type cached struct {
	AlgorithmVersion string             `json:"algorithmVersion"`
	SourceHash       string             `json:"sourceHash"`
	Schema           domain.MetroSchema `json:"schema"`
}

const algorithmVersion = "subway-ref-name-strict-v1"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	directory := flag.String("dir", "data/imports", "schema directory")
	cacheDir := flag.String("cache", "tmp/import-cache", "prepared schemas, keyed by source hash")
	report := flag.String("report", "tmp/import-report.json", "progress and errors")
	only := flag.String("only", "", "one filename stem, for verification or retry")
	prepareOnly := flag.Bool("prepare-only", false, "prepare and validate without writing to the database")
	keepSPB := flag.Bool("keep-spb", false, "leave existing Saint Petersburg unchanged")
	shard := flag.Int("shard", 0, "zero-based partition for independent workers")
	shards := flag.Int("shards", 1, "number of independent workers")
	attempts := flag.Int("attempts", 3, "attempts per city when OSM is unavailable")
	pause := flag.Duration("pause", 2*time.Second, "pause between uncached OSM requests")
	retryFailed := flag.Bool("retry-failed", false, "retry only failures in the existing report, preserving other results")
	flag.Parse()
	if *shards < 1 || *shard < 0 || *shard >= *shards {
		return fmt.Errorf("invalid worker partition")
	}
	if *attempts < 1 || *pause < 0 {
		return fmt.Errorf("attempts must be positive and pause must not be negative")
	}
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return err
	}
	if os.Getenv("OSM_CACHE_DIR") == "" {
		_ = os.Setenv("OSM_CACHE_DIR", filepath.Join(filepath.Dir(*cacheDir), "osm-cache"))
	}
	files, err := filepath.Glob(filepath.Join(*directory, "*.json"))
	if err != nil {
		return err
	}
	var items []item
	slugs, names := map[string]int{}, map[string]int{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var schema domain.MetroSchema
		if err := json.Unmarshal(data, &schema); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if strings.TrimSpace(schema.City.Name) == "" || strings.TrimSpace(schema.City.Slug) == "" {
			return fmt.Errorf("%s: missing city name/slug", file)
		}
		slugs[strings.ToLower(schema.City.Slug)]++
		names[strings.ToLower(strings.TrimSpace(schema.City.Name))]++
		items = append(items, item{file, schema, fmt.Sprintf("%x", sha256.Sum256(data))})
	}
	if err := os.MkdirAll(*cacheDir, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*report), 0755); err != nil {
		return err
	}
	var repo *repository.PostgresRepository
	if !*prepareOnly {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		db, err := repository.OpenPostgres(ctx)
		cancel()
		if err != nil {
			return err
		}
		defer db.Close()
		repo = repository.NewPostgresRepository(db)
	}
	var results []result
	positions := make(map[string]int)
	if *retryFailed {
		data, err := os.ReadFile(*report)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &results); err != nil {
			return err
		}
		for i, old := range results {
			positions[old.File] = i
		}
	}
	failures, success, skipped := 0, 0, 0
	for itemIndex, item := range items {
		if *retryFailed {
			position, exists := positions[item.file]
			if !exists || results[position].Status != "failed" {
				continue
			}
		}
		if itemIndex%*shards != *shard {
			continue
		}
		s := item.schema
		stem := strings.TrimSuffix(filepath.Base(item.file), filepath.Ext(item.file))
		if *only != "" && stem != *only {
			continue
		}
		r := result{File: item.file, Slug: s.City.Slug}
		if slugs[strings.ToLower(s.City.Slug)] > 1 || names[strings.ToLower(strings.TrimSpace(s.City.Name))] > 1 {
			r.Status = "skipped_duplicate"
			skipped++
		} else if *keepSPB && s.City.Slug == "saint-petersburg" {
			r.Status = "kept_existing"
			skipped++
		} else {
			log.Printf("START %s (%s)", stem, s.City.Slug)
			cacheFile := filepath.Join(*cacheDir, stem+".json")
			var cache cached
			if data, err := os.ReadFile(cacheFile); err == nil {
				_ = json.Unmarshal(data, &cache)
			}
			if cache.SourceHash == item.hash && cache.AlgorithmVersion == algorithmVersion {
				s = cache.Schema
			}
			lookup := strings.ReplaceAll(stem, "-", " ")
			ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
			var prepared domain.MetroContent
			var err error
			for attempt := 0; attempt < *attempts; attempt++ {
				prepared, err = importer.Prepare(ctx, lookup, domain.MetroContent{Stations: s.Stations, Lines: s.Lines})
				if err == nil || ctx.Err() != nil {
					break
				}
				if attempt+1 < *attempts {
					log.Printf("RETRY %s attempt %d/%d after 30s: %v", stem, attempt+1, *attempts, err)
					select {
					case <-ctx.Done():
					case <-time.After(30 * time.Second):
					}
				}
			}
			cancel()
			if err == nil {
				s.Stations, s.Lines = prepared.Stations, prepared.Lines
				data, encodeErr := json.MarshalIndent(cached{AlgorithmVersion: algorithmVersion, SourceHash: item.hash, Schema: s}, "", "  ")
				if encodeErr != nil {
					err = encodeErr
				} else {
					err = os.WriteFile(cacheFile, data, 0600)
				}
			}
			if err == nil && repo != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				err = repo.SaveSchema(ctx, s)
				cancel()
			}
			if err != nil {
				r.Status = "failed"
				r.Error = err.Error()
				failures++
			} else {
				r.Status = "imported"
				r.Stations, r.Lines = len(s.Stations), len(s.Lines)
				connected := make(map[int]bool)
				for _, line := range s.Lines {
					for _, edge := range line.Edges {
						connected[edge[0]] = true
						connected[edge[1]] = true
					}
				}
				for _, station := range s.Stations {
					if !connected[station.ID] {
						r.UnconnectedStationIDs = append(r.UnconnectedStationIDs, station.ID)
					}
				}
				if *prepareOnly {
					r.Status = "prepared"
				}
				success++
			}
		}
		if position, exists := positions[item.file]; exists {
			results[position] = r
		} else {
			positions[item.file] = len(results)
			results = append(results, r)
		}
		data, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*report, data, 0600); err != nil {
			return err
		}
		log.Printf("%s %s %s; success=%d failed=%d skipped=%d", r.Status, r.File, r.Error, success, failures, skipped)
		nextPause := *pause
		if (strings.Contains(r.Error, "HTTP 429") || strings.Contains(r.Error, "HTTP 406")) && nextPause < 30*time.Second {
			nextPause = 30 * time.Second
		}
		if r.Status != "skipped_duplicate" && r.Status != "kept_existing" && nextPause > 0 {
			time.Sleep(nextPause)
		}
	}
	if failures > 0 {
		return fmt.Errorf("%d imported/prepared, %d failed, %d skipped; see %s", success, failures, skipped, *report)
	}
	log.Printf("Complete: %d imported/prepared, %d skipped", success, skipped)
	return nil
}
