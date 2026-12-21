package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func TestCreateSchemaDoesNotOverwrite(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE cities (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name text NOT NULL, slug text UNIQUE NOT NULL
 ); CREATE TEMP TABLE metro_schemas (
  city_id bigint PRIMARY KEY, schema jsonb, updated_at timestamptz DEFAULT now()
 );`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresRepository(db)
	original := domain.MetroSchema{City: domain.City{Name: "Original", Slug: "original"},
		Stations: []domain.Station{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}},
		Lines:    []domain.MetroLine{{ID: 1, Name: "Line", Color: "#123456", Stations: []int{1, 2}, Edges: [][2]int{{1, 2}}}},
	}
	if err = repo.CreateSchema(ctx, original); err != nil {
		t.Fatal(err)
	}
	for _, c := range []domain.City{{Name: "Renamed", Slug: "original"}, {Name: " original ", Slug: "another-slug"}} {
		changed := original
		changed.City = c
		if err = repo.CreateSchema(ctx, changed); !errors.Is(err, ErrCityAlreadyExists) {
			t.Fatalf("expected conflict: %v", err)
		}
	}
	stored, err := repo.GetSchemaBySlug(ctx, "original")
	if err != nil {
		t.Fatal(err)
	}
	if stored.City.Name != "Original" || stored.Stations[0].Name != "A" {
		t.Fatalf("original overwritten: %+v", stored)
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM cities`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("duplicate city created: %d", count)
	}
	original.City.Name = "Updated"
	if err = repo.SaveSchema(ctx, original); err != nil {
		t.Fatal(err)
	}
	stored, err = repo.GetSchemaBySlug(ctx, "original")
	if err != nil {
		t.Fatal(err)
	}
	if stored.City.Name != "Updated" {
		t.Fatal("SaveSchema stopped updating existing cities")
	}
}
