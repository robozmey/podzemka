\set ON_ERROR_STOP on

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

SELECT length(btrim(:'city_name')) > 0 AS has_city_name \gset
\if :has_city_name
\else
\echo 'City name cannot be empty.'
\quit 2
\endif

BEGIN;

CREATE TEMP TABLE selected_city_to_delete ON COMMIT DROP AS
SELECT
    city.id AS city_id,
    city.name AS city_name,
    city.slug,
    COALESCE(jsonb_array_length(metro.schema->'stations'), 0) AS station_count
FROM cities AS city
LEFT JOIN metro_schemas AS metro ON metro.city_id = city.id
WHERE lower(btrim(city.name)) = lower(btrim(:'city_name'));

DO $$
DECLARE
    matched_count BIGINT;
BEGIN
    SELECT count(*) INTO matched_count FROM pg_temp.selected_city_to_delete;
    IF matched_count <> 1 THEN
        RAISE EXCEPTION 'Expected exactly one city with that name, found %', matched_count;
    END IF;
END
$$;

SELECT city_name, slug, station_count
FROM selected_city_to_delete;

DELETE FROM cities AS city
USING selected_city_to_delete AS target
WHERE city.id = target.city_id
RETURNING city.id, city.name, city.slug;

COMMIT;
