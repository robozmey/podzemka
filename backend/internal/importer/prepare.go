package importer

import (
	"context"
	"fmt"
	"strings"

	"github.com/robozmey/podzemka/backend/internal/domain"
	"github.com/robozmey/podzemka/backend/internal/overpass"
)

type Enricher func(context.Context, string, domain.MetroContent) (domain.MetroContent, error)

func Prepare(ctx context.Context, name string, content domain.MetroContent) (domain.MetroContent, error) {
	return PrepareWith(ctx, name, content, overpass.EnrichContentEdges)
}

func PrepareWith(ctx context.Context, name string, content domain.MetroContent, enrich Enricher) (domain.MetroContent, error) {
	content.Lines = append([]domain.MetroLine(nil), content.Lines...)
	for i := range content.Lines {
		line := &content.Lines[i]
		if line.Stations == nil {
			continue
		}
		ids := make([]int, 0, len(line.Stations))
		for _, id := range line.Stations {
			if len(ids) == 0 || ids[len(ids)-1] != id {
				ids = append(ids, id)
			}
		}
		line.Stations = ids
	}
	if err := content.Validate(); err != nil {
		return content, err
	}
	if len(content.Stations) == 0 || len(content.Lines) == 0 {
		return content, fmt.Errorf("schema must contain stations and lines")
	}
	if err := content.ValidateConnections(); err != nil {
		if strings.TrimSpace(name) == "" {
			return content, fmt.Errorf("city name is required to restore OSM connections")
		}
		if enrich == nil {
			return content, fmt.Errorf("OSM route enricher is not configured")
		}
		var enrichErr error
		content, enrichErr = enrich(ctx, name, content)
		if enrichErr != nil {
			return content, fmt.Errorf("restore OSM connections: %w", enrichErr)
		}
	}
	if err := content.Validate(); err != nil {
		return content, fmt.Errorf("invalid enriched schema: %w", err)
	}
	if err := content.ValidateConnections(); err != nil {
		return content, fmt.Errorf("incomplete OSM connections: %w", err)
	}
	return content, nil
}
