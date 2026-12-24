\set ON_ERROR_STOP on

\if :{?station_name}
\else
\echo 'Pass an exact station name with -v station_name="...".'
\quit 2
\endif

\if :{?city_name}
\else
\echo 'Pass an exact city name with -v city_name="...".'
\quit 2
\endif

\if :{?confirm_delete}
\else
\echo 'Pass -v confirm_delete=DELETE to confirm the operation.'
\quit 2
\endif

SELECT :'confirm_delete' = 'DELETE' AS delete_confirmed \gset
\if :delete_confirmed
\else
\echo 'Deletion was not confirmed. Use -v confirm_delete=DELETE.'
\quit 2
\endif

SELECT length(btrim(:'station_name')) > 0 AS has_station_name \gset
\if :has_station_name
\else
\echo 'Station name cannot be empty.'
\quit 2
\endif

SELECT length(btrim(:'city_name')) > 0 AS has_city_name \gset
\if :has_city_name
\else
\echo 'City name cannot be empty.'
\quit 2
\endif

BEGIN;

CREATE TEMP TABLE selected_city ON COMMIT DROP AS
SELECT id AS city_id, name AS city_name
FROM cities
WHERE lower(btrim(name)) = lower(btrim(:'city_name'));

DO $$
DECLARE
    matched_count BIGINT;
BEGIN
    SELECT count(*) INTO matched_count FROM pg_temp.selected_city;
    IF matched_count <> 1 THEN
        RAISE EXCEPTION 'Expected exactly one city with that name, found %', matched_count;
    END IF;
END
$$;

CREATE TEMP TABLE selected_city_station ON COMMIT DROP AS
SELECT
    city.city_id,
    city.city_name,
    (station.value->>'id')::BIGINT AS station_id,
    station.value->>'name' AS station_name
FROM selected_city AS city
JOIN metro_schemas AS metro ON metro.city_id = city.city_id
CROSS JOIN LATERAL jsonb_array_elements(metro.schema->'stations') AS station(value)
WHERE station.value->>'name' = btrim(:'station_name');

DO $$
DECLARE
    matched_count BIGINT;
BEGIN
    SELECT count(*) INTO matched_count FROM pg_temp.selected_city_station;
    IF matched_count <> 1 THEN
        RAISE EXCEPTION 'Expected exactly one station with that name in the selected city, found %', matched_count;
    END IF;
END
$$;

SELECT city_name, station_id, station_name
FROM selected_city_station;

UPDATE metro_schemas AS metro
SET schema = jsonb_set(
    jsonb_set(
        metro.schema,
        '{stations}',
        (
            SELECT COALESCE(jsonb_agg(station.value ORDER BY station.ordinality), '[]'::jsonb)
            FROM jsonb_array_elements(metro.schema->'stations')
                 WITH ORDINALITY AS station(value, ordinality)
            WHERE (station.value->>'id')::BIGINT <> target.station_id
        ),
        true
    ),
    '{lines}',
    (
        SELECT COALESCE(
            jsonb_agg(
                jsonb_set(
                    jsonb_set(
                        line.value,
                        '{stations}',
                        (
                            SELECT COALESCE(jsonb_agg(line_station.value ORDER BY line_station.ordinality), '[]'::jsonb)
                            FROM jsonb_array_elements(line.value->'stations')
                                 WITH ORDINALITY AS line_station(value, ordinality)
                            WHERE line_station.value::TEXT <> target.station_id::TEXT
                        ),
                        true
                    ),
                    '{edges}',
                    (
                        SELECT COALESCE(jsonb_agg(edge.value ORDER BY edge.ordinality), '[]'::jsonb)
                        FROM jsonb_array_elements(
                            CASE
                                WHEN jsonb_typeof(line.value->'edges') = 'array' THEN line.value->'edges'
                                ELSE '[]'::jsonb
                            END
                        ) WITH ORDINALITY AS edge(value, ordinality)
                        WHERE NOT EXISTS (
                            SELECT 1
                            FROM jsonb_array_elements(edge.value) AS endpoint(value)
                            WHERE endpoint.value::TEXT = target.station_id::TEXT
                        )
                    ),
                    true
                )
                ORDER BY line.ordinality
            ),
            '[]'::jsonb
        )
        FROM jsonb_array_elements(metro.schema->'lines')
             WITH ORDINALITY AS line(value, ordinality)
    ),
    true
),
updated_at = now()
FROM selected_city_station AS target
WHERE metro.city_id = target.city_id
RETURNING metro.city_id;

COMMIT;
