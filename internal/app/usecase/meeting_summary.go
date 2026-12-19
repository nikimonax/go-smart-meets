package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase/helper"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

var (
	ErrNoTranscription = errors.New("meeting has no transcription")
)

type SummaryMeetingUseCase struct {
	processor *helper.AttachmentProcessor
}

func (usecase *SummaryMeetingUseCase) Execute(
	ctx context.Context,
	data dto.SummaryMeeting,
) error {
	return usecase.processor.Execute(ctx, data.MeetingID)
}

func NewSummaryMeetingUseCase(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
	summary interfaces.SummaryClient,
) *SummaryMeetingUseCase {
	config := helper.AttachmentProcessConfig{
		Step:        domain.MeetingProcessSummaryStep,
		ContentType: "text/plain",

		Source: func(meeting *domain.Meeting) *domain.ObjectMetadata {
			return meeting.Attachments.Transcription
		},
		ErrNoSource: ErrNoTranscription,

		Transform: summary.Summary,

		Attach: (*domain.Meeting).SetSummaryMetadata,
	}

	return &SummaryMeetingUseCase{
		processor: helper.NewAttachmentProcessor(logger, uow, objects, config),
	}
}
