package domain

import (
	"iter"
	"time"
)

type User struct {
	ID           UserID
	Usename      string
	PasswordHash string
}

func NewUser(username string, passwordHash string) *User {
	return &User{
		ID:           NewUserID(),
		Usename:      username,
		PasswordHash: passwordHash,
	}
}

type ObjectUpload struct {
	ID     UploadID
	Key    ObjectKey
	Status UploadStatus

	CreatedBy *UserID
	CreatedAt time.Time
}

func NewObjectUpload(key ObjectKey) *ObjectUpload {
	return &ObjectUpload{
		ID:     NewUploadID(),
		Key:    key,
		Status: UploadPending,
	}
}

func NewUserObjectUpload(key ObjectKey, user UserID) *ObjectUpload {
	return &ObjectUpload{
		ID:        NewUploadID(),
		Key:       key,
		Status:    UploadPending,
		CreatedBy: &user,
	}
}

func (upload *ObjectUpload) MarkCompleted() error {
	if upload.Status != UploadPending {
		return ErrUploadCompleted
	}

	upload.Status = UploadCompleted
	return nil
}

type ObjectMetadata struct {
	Key         ObjectKey
	ContentType string
	Size        int64
	SHA256      string
}

type MeetingAttachments struct {
	Audio         *ObjectMetadata
	Transcription *ObjectMetadata
	Summary       *ObjectMetadata
}

func (attachments *MeetingAttachments) Iter() iter.Seq2[AttachmentKind, ObjectMetadata] {
	return func(yield func(AttachmentKind, ObjectMetadata) bool) {
		if attachments.Audio != nil &&
			!yield(AttachmentKindAudio, *attachments.Audio) {
			return
		}

		if attachments.Transcription != nil &&
			!yield(AttachmentKindTranscription, *attachments.Transcription) {
			return
		}

		if attachments.Summary != nil &&
			!yield(AttachmentKindSummary, *attachments.Summary) {
			return
		}
	}
}

type Meeting struct {
	ID   MeetingID
	Name string

	CreatedBy UserID
	CreatedAt time.Time

	Status      MeetingStatus
	Attachments MeetingAttachments
}

func NewMeeting(creator UserID) *Meeting {
	return &Meeting{
		ID:        NewMeetingID(),
		Status:    MeetingCreated,
		CreatedBy: creator,
	}
}

func (meeting *Meeting) SetAudioMetadata(metadata ObjectMetadata) {
	meeting.Attachments.Audio = &metadata
}

func (meeting *Meeting) SetTranscriptionMetadata(metadata ObjectMetadata) {
	meeting.Attachments.Transcription = &metadata
}

func (meeting *Meeting) SetSummaryMetadata(metadata ObjectMetadata) {
	meeting.Attachments.Summary = &metadata
}
