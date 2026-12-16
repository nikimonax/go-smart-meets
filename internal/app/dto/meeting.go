package dto

import (
	"io"

	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type CreateMeeting struct {
	UserID domain.UserID

	AudioContentStream io.Reader
	AudioContentType   string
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
	MeetingID domain.MeetingID
	Kind      domain.AttachmentKind
}

type GetMeetingAttachmentResult struct {
	Metadata domain.ObjectMetadata

	ContentStream io.ReadCloser
}

type FindMeetingAttachment struct {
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
	MeetingID domain.MeetingID
}

type ListMeetings struct {
	UserID domain.UserID
}
