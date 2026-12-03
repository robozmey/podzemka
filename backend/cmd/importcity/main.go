package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/robozmey/podzemka/backend/internal/domain"
	"github.com/robozmey/podzemka/backend/internal/importer"
	"github.com/robozmey/podzemka/backend/internal/repository"
)

func main() {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Fatal(err)
	}

	file := flag.String("file", "", "путь к JSON-файлу схемы")
	name := flag.String("name", "", "название города")
	slug := flag.String("slug", "", "slug города")
	flag.Parse()

	if *file == "" || *name == "" || *slug == "" {
		log.Fatal("необходимо указать путь к JSON-файлу, название города и slug города")
	}

	data, err := os.ReadFile(*file)
	if err != nil {
		log.Fatal(err)
	}

	var content domain.MetroContent
	if err := json.Unmarshal(data, &content); err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	content, err = importer.Prepare(ctx, *name, content)
	if err != nil {
		log.Fatal(err)
	}

	schema := domain.MetroSchema{
		City: domain.City{
			Name: *name,
			Slug: *slug,
		},
		Stations: content.Stations,
		Lines:    content.Lines,
	}

	db, err := repository.OpenPostgres(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	repo := repository.NewPostgresRepository(db)

	if err := repo.SaveSchema(ctx, schema); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Город %s успешно сохранен\n", *name)

}
