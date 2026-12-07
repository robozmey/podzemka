package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func TestMetroTopPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(ctx, `
		CREATE TEMP TABLE cities (id bigint, name text, slug text);
		CREATE TEMP TABLE metro_schemas (city_id bigint, schema jsonb);
		INSERT INTO cities VALUES (1, 'Alpha', 'alpha'), (2, 'Beta', 'beta'), (3, 'Gamma', 'gamma'), (4, 'No schema', 'none');
		INSERT INTO metro_schemas VALUES
		(1, '{"stations":[{"id":1},{"id":2}],"lines":[{"stations":[1,2]},{"stations":[1]}]}'),
		(2, '{"stations":[{"id":1},{"id":2},{"id":3}],"lines":[{"stations":[1,2,3]}]}'),
		(3, '{"stations":[{"id":1},{"id":2}],"lines":[{"stations":[1,2]}]}');
	`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresRepository(db)
	maximum := 2
	zero := 0
	for _, tc := range []struct {
		name    string
		options domain.MetroTopOptions
		ids     []int
		total   int
	}{
		{"stations and stable ties", domain.MetroTopOptions{Sort: "stations", Limit: 50}, []int{2, 1, 3}, 3},
		{"case insensitive search", domain.MetroTopOptions{Sort: "stations", Search: "LPH", Limit: 50}, []int{1}, 1},
		{"search with filter", domain.MetroTopOptions{Sort: "stations", Search: "a", MinStations: 3, Limit: 50}, []int{2}, 1},
		{"literal search wildcard", domain.MetroTopOptions{Sort: "stations", Search: "%", Limit: 50}, nil, 0},
		{"ascending stations", domain.MetroTopOptions{Sort: "stations", Direction: "asc", Limit: 50}, []int{1, 3, 2}, 3},
		{"descending stations", domain.MetroTopOptions{Sort: "stations", Direction: "desc", Limit: 50}, []int{2, 1, 3}, 3},
		{"ascending lines", domain.MetroTopOptions{Sort: "lines", Direction: "asc", Limit: 50}, []int{2, 3, 1}, 3},
		{"descending lines", domain.MetroTopOptions{Sort: "lines", Direction: "desc", Limit: 50}, []int{1, 2, 3}, 3},
		{"ascending names", domain.MetroTopOptions{Sort: "name", Direction: "asc", Limit: 50}, []int{1, 2, 3}, 3},
		{"descending names paginated", domain.MetroTopOptions{Sort: "name", Direction: "desc", Limit: 2, Offset: 1}, []int{2, 1}, 3},
		{"lines", domain.MetroTopOptions{Sort: "lines", Limit: 50}, []int{1, 2, 3}, 3},
		{"names and pagination", domain.MetroTopOptions{Sort: "name", Limit: 1, Offset: 1}, []int{2}, 3},
		{"filter", domain.MetroTopOptions{Sort: "stations", MinStations: 3, Limit: 50}, []int{2}, 1},
		{"maximum inclusive", domain.MetroTopOptions{Sort: "stations", MaxStations: &maximum, Limit: 50}, []int{1, 3}, 2},
		{"equal bounds", domain.MetroTopOptions{Sort: "stations", MinStations: 2, MaxStations: &maximum, Limit: 50}, []int{1, 3}, 2},
		{"maximum and pagination", domain.MetroTopOptions{Sort: "stations", MaxStations: &maximum, Limit: 1, Offset: 1}, []int{3}, 2},
		{"explicit zero maximum", domain.MetroTopOptions{Sort: "stations", MaxStations: &zero, Limit: 50}, nil, 0},
		{"empty page retains total", domain.MetroTopOptions{Sort: "stations", Limit: 50, Offset: 100}, nil, 3},
		{"no matches", domain.MetroTopOptions{Sort: "stations", MinStations: 100, Limit: 50}, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := repo.ListMetroTop(ctx, tc.options)
			if err != nil {
				t.Fatal(err)
			}
			if result.Total != tc.total || len(result.Items) != len(tc.ids) || result.Items == nil {
				t.Fatalf("unexpected result: %+v", result)
			}
			for i, id := range tc.ids {
				if result.Items[i].ID != id {
					t.Fatalf("unexpected order: %+v", result.Items)
				}
				if id == 1 && (result.Items[i].StationCount != 2 || result.Items[i].LineCount != 2) {
					t.Fatalf("line membership counted as stations: %+v", result.Items[i])
				}
			}
		})
	}
}
