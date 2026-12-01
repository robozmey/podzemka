package main

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/robozmey/podzemka/backend/data"

	"github.com/robozmey/podzemka/backend/internal/domain"
	"github.com/robozmey/podzemka/backend/internal/repository"
)

var cities = []domain.City{
	{ID: 1, Name: "Санкт-Петербург", Slug: "saint-petersburg"},
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := repository.OpenPostgres(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	repo := repository.NewPostgresRepository(db)
	for _, city := range cities {
		schema := loadSchema(city)
		if err := repo.SaveSchema(ctx, schema); err != nil {
			log.Fatal(err)
		}
		log.Printf("saved %s: %d stations, %d lines", city.Slug, len(schema.Stations), len(schema.Lines))
	}
}

func loadSchema(city domain.City) domain.MetroSchema {
	if city.Slug != "saint-petersburg" {
		log.Fatalf("unknown seed city: %s", city.Slug)
	}

	var schema domain.MetroSchema
	if err := json.Unmarshal(data.SaintPetersburg, &schema); err != nil {
		log.Fatalf("parse %s station data: %v", city.Slug, err)
	}

	schema.City = city
	return schema
}
