package domain

import "uuid"

type (
	UserID = uuid.UUID

	UploadID     = uuid.UUID
	UploadStatus int

	ObjectKey = string

	MeetingID          = uuid.UUID
	MeetingState       string
	MeetingProcessStep string

	AttachmentKind string
)

const (
	UploadPending UploadStatus = iota
	UploadCompleted
)

const (
	MeetingCreated    MeetingState = "created"
	MeetingProcessing MeetingState = "processing"
	MeetingCompleted  MeetingState = "completed"
	MeetingFailed     MeetingState = "failed"
)

const (
	MeetingProcessNoStep         MeetingProcessStep = ""
	MeetingProcessTranscribeStep MeetingProcessStep = "transcribe"
	MeetingProcessSummaryStep    MeetingProcessStep = "summary"
)

const (
	AttachmentKindAudio         AttachmentKind = "audio"
	AttachmentKindTranscription AttachmentKind = "transcription"
	AttachmentKindSummary       AttachmentKind = "summary"
)

const AttachmentKeyPrefix = "attachment/"

func NewUserID() UserID {
	return uuid.New()
}

func NewUploadID() UploadID {
	return uuid.New()
}

func NewAttachmentKey() ObjectKey {
	return AttachmentKeyPrefix + uuid.New().String()
}

func NewMeetingID() MeetingID {
	return uuid.New()
}

func (state MeetingState) String() string {
	return string(state)
}

func (step MeetingProcessStep) String() string {
	return string(step)
}
