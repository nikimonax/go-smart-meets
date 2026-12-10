-- +goose Up

CREATE TABLE IF NOT EXISTS objects (
	id UUID NOT NULL PRIMARY KEY,
	key TEXT NOT NULL UNIQUE,
	content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
	content_size BIGINT NOT NULL,
	content_sha256 TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down

DROP TABLE objects;
