-- +goose Up

CREATE TABLE IF NOT EXISTS uploads (
	id UUID NOT NULL PRIMARY KEY,
	object_key TEXT NOT NULL UNIQUE,
	status INT NOT NULL,
	created_by UUID REFERENCES users (id),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER uploads_set_updated_at
	BEFORE UPDATE ON uploads
	FOR EACH ROW
	EXECUTE FUNCTION set_updated_at();

-- +goose Down

DROP TABLE uploads;
