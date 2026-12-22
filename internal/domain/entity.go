package domain

import (
	"encoding/json/v2"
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

func (attachments *MeetingAttachments) Get(kind AttachmentKind) (ObjectMetadata, bool) {
	switch kind {
	case AttachmentKindAudio:
		if attachments.Audio == nil {
			return ObjectMetadata{}, false
		}

		return *attachments.Audio, true
	case AttachmentKindTranscription:
		if attachments.Transcription == nil {
			return ObjectMetadata{}, false
		}

		return *attachments.Transcription, true
	case AttachmentKindSummary:
		if attachments.Summary == nil {
			return ObjectMetadata{}, false
		}

		return *attachments.Summary, true
	default:
		return ObjectMetadata{}, false
	}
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

type MeetingStatus struct {
	State MeetingState
	Step  MeetingProcessStep

	Attempt   int16
	LastError string
}

type MeetingInfo struct {
	ID   MeetingID
	Name string

	CreatedBy UserID
	CreatedAt time.Time
}

type Meeting struct {
	MeetingInfo

	Status      MeetingStatus
	Attachments MeetingAttachments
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

func (meeting *Meeting) Rename(name string) {
	if name == "" {
		return
	}

	meeting.Name = name
}

func (meeting *Meeting) StartProcess(step MeetingProcessStep) {
	meeting.Status.State = MeetingProcessing

	if meeting.Status.Step != step {
		meeting.Status.Step = step
		meeting.Status.LastError = ""
		meeting.Status.Attempt = 1
	}

	if meeting.Status.LastError != "" {
		meeting.Status.Attempt++
	}
}

func (meeting *Meeting) CompleteProcess() {
	meeting.Status.State = MeetingCompleted
	meeting.Status.Step = MeetingProcessNoStep
	meeting.Status.LastError = ""
}

func (meeting *Meeting) FailProcess(err error, final bool) {
	meeting.Status.LastError = err.Error()

	if final {
		meeting.Status.State = MeetingFailed
		meeting.Status.Step = MeetingProcessNoStep
	}
}

func (meeting *Meeting) RetryProcess() error {
	if meeting.Status.State != MeetingFailed {
		return ErrMeetingNotFailed
	}

	meeting.Status = MeetingStatus{State: MeetingCreated}

	return nil
}

func (meeting *Meeting) CanBeDeleted() error {
	if meeting.Status.State == MeetingProcessing {
		return ErrMeetingProcessing
	}

	return nil
}

const defaultMeetingNameLayout = "2006-01-02 15:04"

func DefaultMeetingName(t time.Time) string {
	return "Встреча " + t.Format(defaultMeetingNameLayout)
}

func NewMeeting(creator UserID) *Meeting {
	return &Meeting{
		ID:        NewMeetingID(),
		Name:      DefaultMeetingName(time.Now()),
		CreatedBy: creator,
		Status:    MeetingStatus{State: MeetingCreated},
	}
}

type MeetingDecision struct {
	Decision string `json:"decision" jsonschema_description:"The decision that was made"`
	Context  string `json:"context"  jsonschema_description:"Brief rationale or discussion context behind the decision"`
}

type MeetingSummary struct {
	Title     string            `json:"title"     jsonschema_description:"Short informative title of up to 10 words, in the language of the meeting"`
	Summary   string            `json:"summary"   jsonschema_description:"Concise summary of 3-6 sentences covering what was discussed and what the meeting resulted in, in the language of the meeting"`
	Topics    []string          `json:"topics"    jsonschema_description:"Main topics that were discussed, each 1-6 words, in the order they were raised, in the language of the meeting, empty if none"`
	Decisions []MeetingDecision `json:"decisions" jsonschema_description:"Decisions that were actually made, without open questions or plans, in the language of the meeting, empty if none"`
}

func ParseMeetingSummary(data []byte) (*MeetingSummary, error) {
	var summary MeetingSummary

	if err := json.Unmarshal(data, &summary); err != nil {
		return nil, err
	}

	return &summary, nil
}
