-- name: UpsertObject :exec
INSERT INTO objects (
	id,
	key,
	content_type,
	content_size,
	content_sha256
) VALUES (
	$1, -- id
	$2, -- key
	$3, -- content_type
	$4, -- content_size
	$5  -- content_sha256
)
ON CONFLICT (key) DO NOTHING; 
