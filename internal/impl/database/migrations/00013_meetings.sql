-- +goose Up

CREATE TABLE IF NOT EXISTS meetings (
	id UUID NOT NULL PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',

	process_state TEXT NOT NULL DEFAULT 'created',
	process_step TEXT NOT NULL DEFAULT '',
	process_attempt SMALLINT NOT NULL DEFAULT 0,
	process_last_error TEXT NOT NULL DEFAULT '',

	created_by UUID NOT NULL REFERENCES users (id),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CONSTRAINT meeting_status_state CHECK (process_state IN ('created', 'processing', 'completed', 'failed')),
	CONSTRAINT meeting_status_process_step CHECK (process_step IN ('', 'transcribe', 'summary'))
);

CREATE TABLE IF NOT EXISTS meeting_attachments (
	meeting_id UUID NOT NULL REFERENCES meetings (id) ON DELETE CASCADE,
	object_key TEXT NOT NULL REFERENCES objects (key),
	kind TEXT NOT NULL,

	PRIMARY KEY (meeting_id, kind),
	CONSTRAINT meeting_attachments_kind CHECK (kind IN ('audio', 'transcription', 'summary'))
);

CREATE TRIGGER meetings_set_updated_at
	BEFORE UPDATE ON meetings
	FOR EACH ROW
	EXECUTE FUNCTION set_updated_at();

-- +goose Down

DROP TABLE meeting_attachments;
DROP TABLE meetings;
