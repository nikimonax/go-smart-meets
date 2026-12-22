-- name: InsertUser :exec
INSERT INTO users (
    id,
    username,
    password_hash
) VALUES (
    $1, -- id
    $2, -- username
    $3  -- password_hash
);

-- name: SelectUser :one
SELECT id, username, password_hash, created_at
FROM users
WHERE id = $1;

-- name: SelectUserByUsername :one
SELECT id, username, password_hash, created_at
FROM users
WHERE username = $1;
