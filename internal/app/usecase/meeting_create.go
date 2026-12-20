package usecase

import (
	"context"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase/helper"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type CreateMeetingUseCase struct {
	logger *slog.Logger

	uploader *helper.Uploader
}

func (usecase *CreateMeetingUseCase) Execute(
	ctx context.Context,
	data dto.CreateMeeting,
) (dto.CreateMeetingResult, error) {
	usecase.logger.DebugContext(ctx, "meeting creation started", "user_id", data.UserID)

	var meetingID domain.MeetingID

	// 1. upload audio and create new meeting with attached audio file
	err := usecase.uploader.Upload(
		ctx,
		helper.UploadParams{
			CreatedBy:      &data.UserID,
			ContentStream:  data.AudioContentStream,
			ContentType:    data.AudioContentType,
			ExpectedSHA256: data.AudioChecksumSHA256,
		},
		func(tr interfaces.Transactional, audioMetadata domain.ObjectMetadata) error {
			meeting := domain.NewMeeting(data.UserID)
			meeting.SetAudioMetadata(audioMetadata)

			if err := tr.Meetings.Add(ctx, meeting); err != nil {
				return err
			}

			// submit meeting audio for transcription
			if err := tr.Background.SubmitMeetingProcess(ctx, meeting.ID); err != nil {
				return err
			}

			meetingID = meeting.ID

			return nil
		},
	)

	if err != nil {
		return dto.CreateMeetingResult{}, err
	}

	usecase.logger.InfoContext(ctx, "new meeting created",
		"user_id", data.UserID,
		"meeting_id", meetingID,
	)

	return dto.CreateMeetingResult{MeetingID: meetingID}, nil
}

func NewCreateMeetingUseCase(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
	detector interfaces.ContentTypeDetector,
	uploaderConfig helper.UploaderConfig,
) *CreateMeetingUseCase {
	return &CreateMeetingUseCase{
		logger:   logger,
		uploader: helper.NewUploader(logger, uow, objects, detector, uploaderConfig),
	}
}
