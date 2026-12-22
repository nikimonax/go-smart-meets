package interfaces

import "errors"

// ErrNotFound is returned when the requested entity does not exist:
// by repositories on Get-style operations and by [ObjectStorage.Download]
// when the object is missing from the storage.
var ErrNotFound = errors.New("not found")

// ErrAlreadyExists is returned by repositories when a new entity
// violates a uniqueness constraint.
var ErrAlreadyExists = errors.New("already exists")

// Errors returned by [TokenIssuer.VerifyAccessToken].
var (
	ErrExpiredToken = errors.New("expired token")
	ErrInvalidToken = errors.New("invalid token")
)
