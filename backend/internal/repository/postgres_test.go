package repository

import (
	"context"
	"testing"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func TestSaveRejectsMissingConnectionsBeforeDatabaseWrite(t *testing.T) {
	repo := NewPostgresRepository(nil)
	err := repo.SaveSchema(context.Background(), domain.MetroSchema{City: domain.City{Name: "City", Slug: "city"}, Stations: []domain.Station{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}}, Lines: []domain.MetroLine{{ID: 1, Name: "Line", Color: "#123456", Stations: []int{1, 2}}}})
	if err == nil {
		t.Fatal("accepted missing connections")
	}
}
