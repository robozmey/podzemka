SELECT
    c.id,
    c.name,
    c.slug,
    jsonb_array_length(m.schema->'stations') AS station_count,
    jsonb_array_length(m.schema->'lines') AS line_count
FROM cities AS c
JOIN metro_schemas AS m ON m.city_id = c.id
ORDER BY station_count DESC, c.name ASC, c.id ASC;
