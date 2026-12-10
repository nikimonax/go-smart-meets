package domain

import "errors"

var (
	ErrUploadCompleted = errors.New("already completed")
)
