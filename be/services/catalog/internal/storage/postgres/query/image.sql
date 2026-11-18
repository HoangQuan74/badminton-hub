-- name: CreateVenueImage :one
INSERT INTO catalog.venue_images (id, venue_id, object_key, content_type, size_bytes)
VALUES (sqlc.arg(id), sqlc.arg(venue_id), sqlc.arg(object_key), sqlc.arg(content_type), sqlc.arg(size_bytes))
RETURNING id, venue_id, object_key, content_type, size_bytes, created_at;

-- name: ListVenueImages :many
SELECT id, venue_id, object_key, content_type, size_bytes, created_at
FROM catalog.venue_images WHERE venue_id = $1 ORDER BY created_at, id;

-- name: GetVenueImage :one
SELECT id, venue_id, object_key, content_type, size_bytes, created_at
FROM catalog.venue_images WHERE id = $1;
