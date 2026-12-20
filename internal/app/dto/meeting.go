package dto

import (
	"io"

	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type CreateMeeting struct {
	UserID domain.UserID

	AudioContentStream io.Reader
	AudioContentType   string

	AudioChecksumSHA256 *string
}

type CreateMeetingResult struct {
	MeetingID domain.MeetingID
}

type TranscribeMeeting struct {
	MeetingID domain.MeetingID
}

type SummaryMeeting struct {
	MeetingID domain.MeetingID
}

type GetMeetingAttachment struct {
	UserID    domain.UserID
	MeetingID domain.MeetingID
	Kind      domain.AttachmentKind
}

type GetMeetingAttachmentResult struct {
	Metadata domain.ObjectMetadata

	ContentStream io.ReadCloser
}

type FindMeetingAttachment struct {
	UserID    domain.UserID
	MeetingID domain.MeetingID
	Kind      domain.AttachmentKind
	Query     string
}

type Span struct {
	Start int
	End   int
}

type Match struct {
	LineNumber int
	Snippet    string
	Score      float64
	Spans      []Span
}

type GetMeetingStatus struct {
	UserID    domain.UserID
	MeetingID domain.MeetingID
}

type RetryMeeting struct {
	UserID    domain.UserID
	MeetingID domain.MeetingID
}

type DeleteMeeting struct {
	UserID    domain.UserID
	MeetingID domain.MeetingID
}

type ChatMeeting struct {
	UserID    domain.UserID
	MeetingID domain.MeetingID
	Question  string
}

type ChatMeetingResult struct {
	Answer string
}

type ListMeetings struct {
	UserID domain.UserID
}
