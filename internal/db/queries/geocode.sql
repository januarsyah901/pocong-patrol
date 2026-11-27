-- name: LookupGeocode :one
SELECT * FROM geocode_cache WHERE query_norm = $1 AND expires_at > now();

-- name: UpsertGeocode :exec
INSERT INTO geocode_cache (query_norm, found, lat, lng, display_name, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (query_norm) DO UPDATE SET
    found = EXCLUDED.found, lat = EXCLUDED.lat, lng = EXCLUDED.lng,
    display_name = EXCLUDED.display_name, expires_at = EXCLUDED.expires_at;
