package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/joho/godotenv"
	"github.com/robozmey/podzemka/backend/internal/overpass"
	"github.com/robozmey/podzemka/backend/internal/repository"
	"github.com/robozmey/podzemka/backend/internal/stationwatch"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	reportPath := flag.String("report", filepath.Join("tmp", "stationwatch-report.json"), "путь к JSON-отчёту проверки")
	only := flag.String("only", "", "проверить только один город по точному названию или slug")
	flag.Parse()

	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("загрузить .env: %w", err)
	}

	ctx := context.Background()
	openCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	db, err := repository.OpenPostgres(openCtx)
	cancel()
	if err != nil {
		return err
	}
	defer db.Close()

	report, checkErr := stationwatch.CheckOnce(ctx, repository.NewPostgresRepository(db), overpass.FetchCityFresh, *only)
	if err := writeReport(*reportPath, report); err != nil {
		return fmt.Errorf("сохранить отчёт %q: %w", *reportPath, err)
	}

	changes := 0
	for _, city := range report.Cities {
		if len(city.AppearedStations)+len(city.MissingStations) > 0 {
			changes++
		}
	}
	log.Printf("Проверено городов: %d; с изменениями: %d; отчёт: %s", len(report.Cities), changes, *reportPath)
	if checkErr != nil {
		return fmt.Errorf("проверка завершилась с ошибками; отчёт сохранён: %w", checkErr)
	}
	return nil
}

func writeReport(path string, report stationwatch.CheckReport) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("encode station watch report: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".stationwatch-report-*")
	if err != nil {
		return fmt.Errorf("create temporary report: %w", err)
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)

	if _, err := file.Write(data); err != nil {
		return errors.Join(fmt.Errorf("write temporary report: %w", err), file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(fmt.Errorf("sync temporary report: %w", err), file.Close())
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temporary report: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace report: %w", err)
	}
	return nil
}
