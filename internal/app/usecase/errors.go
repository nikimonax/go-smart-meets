package usecase

import "errors"

var (
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
	ErrWeakPassword        = errors.New("weak password")

	// ErrNoAttachment is returned when the meeting has no attachment
	// of the requested kind. The kind is appended when wrapped.
	ErrNoAttachment = errors.New("meeting has no attachment")

	// ErrEmptyQuery is returned when the search query is empty.
	ErrEmptyQuery = errors.New("query is empty")
)
