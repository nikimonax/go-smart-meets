-- +goose Up

CREATE TABLE IF NOT EXISTS users (
	id UUID NOT NULL PRIMARY KEY,
	username TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down

DROP TABLE users;
