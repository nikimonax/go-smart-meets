-- name: InsertMeeting :exec
INSERT INTO meetings (
	id,
	name,
	process_state,
	process_step,
	process_attempt,
	process_last_error,
	created_by
) VALUES (
	$1, -- id
	$2, -- name
	$3, -- state
	$4, -- process_step
	$5, -- process_attempt
	$6, -- process_last_error
	$7  -- created_by
);

-- name: SelectMeeting :one
SELECT 
	id,
	name,
	process_state,
	process_step,
	process_attempt,
	process_last_error,
	created_by,
	created_at,
	updated_at
FROM meetings
WHERE id = $1;

-- name: SelectUserMeeting :one
SELECT
	id,
	name,
	process_state,
	process_step,
	process_attempt,
	process_last_error,
	created_by,
	created_at,
	updated_at
FROM meetings
WHERE id = $1 AND created_by = $2;

-- name: SelectUserMeetings :many
SELECT
	id,
	name,
	created_by,
	created_at,
	updated_at
FROM meetings
WHERE created_by = $1
ORDER BY created_at DESC;

-- name: UpdateMeeting :exec
UPDATE meetings SET
	name = $2,
	process_state = $3,
	process_step = $4,
	process_attempt = $5,
	process_last_error = $6
WHERE id = $1;

-- name: DeleteMeeting :exec
DELETE FROM meetings
WHERE id = $1;

-- name: DeleteMeetingObjects :exec
DELETE FROM objects AS o
WHERE o.key = ANY(@keys::text[])
  AND NOT EXISTS (
    SELECT 1
    FROM meeting_attachments AS a
    WHERE a.object_key = o.key
  );


-- name: UpsertMeetingAttachment :exec
INSERT INTO meeting_attachments (
	meeting_id,
	kind,
	object_key
) VALUES (
	$1, -- meeting_id
	$2, -- kind
	$3  -- object_key
)
ON CONFLICT (meeting_id, kind) DO UPDATE
SET object_key = excluded.object_key;

-- name: SelectMeetingAttachments :many
SELECT
	a.meeting_id,
	a.kind,
	a.object_key,
	o.content_type,
	o.content_size,
	o.content_sha256
FROM meeting_attachments AS a
JOIN objects AS o ON o.key = a.object_key
WHERE a.meeting_id = $1;

-- name: DeleteMeetingAttachment :exec
DELETE FROM meeting_attachments
WHERE meeting_id = $1 AND kind = $2;
