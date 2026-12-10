package domain

import "uuid"

type (
	UserID = uuid.UUID

	UploadID     = uuid.UUID
	UploadStatus int

	ObjectKey = string

	MeetingID     = uuid.UUID
	MeetingStatus int

	AttachmentKind string
)

const (
	UploadPending UploadStatus = iota
	UploadCompleted
)

const (
	MeetingCreated MeetingStatus = iota
	MeetingProcessing
	MeetingTranscribed
	MeetingSummarized
	MeetingCompleted
	MeetingFailed
)

const (
	AttachmentKindAudio         AttachmentKind = "audio"
	AttachmentKindTranscription AttachmentKind = "transcription"
	AttachmentKindSummary       AttachmentKind = "summary"
)

func NewUserID() UserID {
	return uuid.New()
}

func NewUploadID() UploadID {
	return uuid.New()
}

func NewObjectKey() ObjectKey {
	return uuid.New().String()
}

func NewMeetingID() MeetingID {
	return uuid.New()
}
