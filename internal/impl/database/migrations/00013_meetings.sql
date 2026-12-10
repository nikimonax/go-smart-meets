-- +goose Up

CREATE TABLE IF NOT EXISTS meetings (
	id UUID NOT NULL PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	status INT NOT NULL,
	created_by UUID NOT NULL REFERENCES users (id),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER meetings_set_updated_at
	BEFORE UPDATE ON meetings
	FOR EACH ROW
	EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS meeting_attachments (
	meeting_id UUID NOT NULL REFERENCES meetings (id) ON DELETE CASCADE,
	object_key TEXT NOT NULL REFERENCES objects (key),
	kind TEXT NOT NULL,

	PRIMARY KEY (meeting_id, kind),
	CONSTRAINT meeting_attachments_kind CHECK (kind IN ('audio', 'transcription', 'summary'))
);

-- +goose Down

DROP TABLE meeting_attachments;
DROP TABLE meetings;
