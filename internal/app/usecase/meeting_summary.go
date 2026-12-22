package usecase

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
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
	detector interfaces.ContentTypeDetector,
	uploaderConfig helper.UploaderConfig,
) *SummaryMeetingUseCase {
	config := helper.AttachmentProcessConfig{
		Step:        domain.MeetingProcessSummaryStep,
		ContentType: "application/json",

		Source: func(meeting *domain.Meeting) *domain.ObjectMetadata {
			return meeting.Attachments.Transcription
		},
		ErrNoSource: ErrNoTranscription,

		Transform: summary.Summary,

		OnResult: func(
			_ context.Context,
			meeting *domain.Meeting,
			result io.Reader,
		) (io.Reader, error) {
			data, err := io.ReadAll(result)

			if err != nil {
				return nil, err
			}

			parsed, err := domain.ParseMeetingSummary(data)

			if err != nil {
				return nil, fmt.Errorf("parse meeting summary: %w", err)
			}

			meeting.Rename(parsed.Title)

			return bytes.NewReader(data), nil
		},

		Attach: (*domain.Meeting).SetSummaryMetadata,
	}

	return &SummaryMeetingUseCase{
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
