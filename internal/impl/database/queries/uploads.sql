-- name: InsertUpload :exec
INSERT INTO uploads (
	id,
	object_key,
	status,
	created_by
) VALUES (
	$1, -- id
	$2, -- object_key
	$3, -- status
	$4  -- created_by
);

-- name: SelectUpload :one
SELECT id, object_key, status, created_by, created_at, updated_at
FROM uploads
WHERE id = $1;

-- name: SelectUploadByKey :one
SELECT id, object_key, status, created_by, created_at, updated_at
FROM uploads
WHERE object_key = $1;

-- name: UpdateUpload :exec
UPDATE uploads SET
	object_key = $2,
	status = $3,
	created_by = $4
WHERE id = $1;

-- name: SelectPendingUploadsBefore :many
SELECT id, object_key, status, created_by, created_at, updated_at
FROM uploads
WHERE status = $1 AND created_at < $2
ORDER BY created_at;

-- name: DeleteUpload :exec
DELETE FROM uploads
WHERE id = $1;
