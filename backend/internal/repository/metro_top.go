package repository

import (
	"context"
	"fmt"

	"github.com/robozmey/podzemka/backend/internal/domain"
)

func (r *PostgresRepository) ListMetroTop(ctx context.Context, options domain.MetroTopOptions) (domain.MetroTopResult, error) {
	result := domain.MetroTopResult{Items: make([]domain.MetroTopItem, 0), Limit: options.Limit, Offset: options.Offset}
	column, ok := map[string]string{
		"stations": "station_count",
		"lines":    "line_count",
		"name":     "name",
	}[options.Sort]
	if !ok || options.MinStations < 0 || options.Limit < 1 || options.Limit > 100 || options.Offset < 0 {
		return result, fmt.Errorf("invalid metro top options")
	}
	direction := options.Direction
	if direction == "" {
		direction = "desc"
		if options.Sort == "name" {
			direction = "asc"
		}
	}
	sqlDirection, ok := map[string]string{"asc": "ASC", "desc": "DESC"}[direction]
	if !ok {
		return result, fmt.Errorf("invalid metro top direction")
	}
	order := column + " " + sqlDirection
	if options.Sort != "name" {
		order += ", name ASC"
	}
	order += ", id ASC"
	if options.MaxStations != nil && (*options.MaxStations < 0 || options.MinStations > *options.MaxStations) {
		return result, fmt.Errorf("invalid metro top station range")
	}
	rows, err := r.db.QueryContext(ctx, `
		WITH stats AS (
			SELECT c.id, c.name, c.slug,
				jsonb_array_length(m.schema->'stations') AS station_count,
				jsonb_array_length(m.schema->'lines') AS line_count
			FROM cities c
			JOIN metro_schemas m ON m.city_id = c.id
			WHERE jsonb_array_length(m.schema->'stations') >= $1
				AND ($4::bigint IS NULL OR jsonb_array_length(m.schema->'stations') <= $4)
				AND ($5::text = '' OR strpos(lower(c.name), lower($5)) > 0)
		), page AS (
			SELECT * FROM stats ORDER BY `+order+` LIMIT $2 OFFSET $3
		)
		SELECT totals.total, COALESCE(page.id, 0), COALESCE(page.name, ''),
			COALESCE(page.slug, ''), COALESCE(page.station_count, 0), COALESCE(page.line_count, 0)
		FROM (SELECT count(*) AS total FROM stats) totals
		LEFT JOIN page ON true
		ORDER BY `+order, options.MinStations, options.Limit, options.Offset, options.MaxStations, options.Search)
	if err != nil {
		return result, wrapPostgresError("list metro top", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item domain.MetroTopItem
		if err := rows.Scan(&result.Total, &item.ID, &item.Name, &item.Slug, &item.StationCount, &item.LineCount); err != nil {
			return result, wrapPostgresError("scan metro top", err)
		}
		if item.ID != 0 {
			result.Items = append(result.Items, item)
		}
	}
	if err := rows.Err(); err != nil {
		return result, wrapPostgresError("iterate metro top", err)
	}
	return result, nil
}
