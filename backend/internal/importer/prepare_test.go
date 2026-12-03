package importer

import (
	"context"
	"errors"
	"testing"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func sample() domain.MetroContent {
	return domain.MetroContent{
		Stations: []domain.Station{{ID: 1, Name: "A", Year: 1978}, {ID: 2, Name: "B"}},
		Lines:    []domain.MetroLine{{ID: 1, Name: "Line", Color: "#123456", Stations: []int{1, 2}}},
	}
}

func TestPrepareRequiresSuccessfulEnrichment(t *testing.T) {
	for _, tc := range []struct {
		name   string
		enrich Enricher
	}{
		{"network failure", func(_ context.Context, _ string, c domain.MetroContent) (domain.MetroContent, error) {
			return c, errors.New("offline")
		}},
		{"no routes returned", func(_ context.Context, _ string, c domain.MetroContent) (domain.MetroContent, error) { return c, nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := PrepareWith(context.Background(), "City", sample(), tc.enrich); err == nil {
				t.Fatal("accepted missing connections")
			}
		})
	}
}

func TestPrepareCallsEnricherAndPreservesMetadata(t *testing.T) {
	called := false
	input := sample()
	input.Lines[0].Stations = []int{1, 1, 2}
	output, err := PrepareWith(context.Background(), "City", input, func(_ context.Context, name string, c domain.MetroContent) (domain.MetroContent, error) {
		called = true
		if name != "City" || len(c.Lines[0].Stations) != 2 {
			t.Fatal("incorrect preparation")
		}
		c.Lines[0].Edges = [][2]int{{1, 2}}
		return c, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !called || output.Stations[0].Year != 1978 || len(input.Lines[0].Stations) != 3 {
		t.Fatal("metadata lost or input mutated")
	}
}

func TestPrepareReusesCompleteEdgesWithoutNetwork(t *testing.T) {
	input := sample()
	input.Lines[0].Edges = [][2]int{{1, 2}}
	if _, err := PrepareWith(context.Background(), "City", input, func(context.Context, string, domain.MetroContent) (domain.MetroContent, error) {
		t.Fatal("unexpected network call")
		return domain.MetroContent{}, nil
	}); err != nil {
		t.Fatal(err)
	}
}
