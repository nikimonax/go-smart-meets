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


-- name: SelectOrphanObjectsBefore :many
SELECT o.key
FROM objects AS o
WHERE o.created_at < $1
  AND NOT EXISTS (
    SELECT 1
    FROM meeting_attachments AS a
    WHERE a.object_key = o.key
  );

-- name: DeleteObject :exec
DELETE FROM objects
WHERE key = $1;
