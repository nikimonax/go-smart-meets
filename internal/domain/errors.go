package domain

import "errors"

var (
	ErrUploadCompleted = errors.New("already completed")

	ErrMeetingNotFailed = errors.New("meeting processing has not failed")

	ErrMeetingProcessing = errors.New("meeting processing is in progress")
)
