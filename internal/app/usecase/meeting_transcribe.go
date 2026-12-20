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
	ErrNoAudio = errors.New("meeting has no audio")
)

type TranscribeMeetingUseCase struct {
	processor *helper.AttachmentProcessor
}

func (usecase *TranscribeMeetingUseCase) Execute(
	ctx context.Context,
	data dto.TranscribeMeeting,
) error {
	return usecase.processor.Execute(ctx, data.MeetingID)
}

func NewTranscribeMeetingUseCase(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
	transcript interfaces.TranscriptionClient,
	detector interfaces.ContentTypeDetector,
	uploaderConfig helper.UploaderConfig,
) *TranscribeMeetingUseCase {
	config := helper.AttachmentProcessConfig{
		Step:        domain.MeetingProcessTranscribeStep,
		ContentType: "text/plain",

		Source: func(meeting *domain.Meeting) *domain.ObjectMetadata {
			return meeting.Attachments.Audio
		},
		ErrNoSource: ErrNoAudio,

		Transform: transcript.Transcribe,

		Attach: (*domain.Meeting).SetTranscriptionMetadata,
	}

	return &TranscribeMeetingUseCase{
		processor: helper.NewAttachmentProcessor(
			logger,
			uow,
			objects,
			detector,
			uploaderConfig,
			config,
		),
	}
}
