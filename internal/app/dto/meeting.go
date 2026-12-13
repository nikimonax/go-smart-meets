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

type MeetingProcessParams struct {
	MeetingID domain.MeetingID
}
