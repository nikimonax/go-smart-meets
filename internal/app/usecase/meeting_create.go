package usecase

import (
	"context"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type CreateMeetingUseCase struct {
	logger *slog.Logger

	uow     interfaces.UnitOfWork
	objects interfaces.ObjectStorage
}

func (usecase *CreateMeetingUseCase) Execute(
	ctx context.Context,
	data dto.CreateMeeting,
) (dto.CreateMeetingResult, error) {
	var (
		audioObjectKey = domain.NewObjectKey()
		audioUploadID  domain.UploadID

		meetingID domain.MeetingID
	)

	usecase.logger.InfoContext(ctx, "new audio upload", "upload_id", audioUploadID)

	// 1. create new user upload
	err := usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		upload := domain.NewUserObjectUpload(audioObjectKey, data.UserID)

		if err := tr.Uploads.Add(ctx, upload); err != nil {
			return err
		}

		audioUploadID = upload.ID
		return nil
	})

	if err != nil {
		return dto.CreateMeetingResult{}, err
	}

	// 2. upload to object storage
	uploadResult, err := usecase.objects.Upload(ctx, &dto.ObjectUploadParams{
		Key:           audioObjectKey,
		ContentStream: data.AudioContentStream,
		ContentType:   data.AudioContentType,
	})
	// TODO: verify sha256 after upload

	if err != nil {
		return dto.CreateMeetingResult{}, err
	}

	usecase.logger.InfoContext(ctx, "audio upload done", "upload_id", audioUploadID)

	// 3. create new meeting
	err = usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		// 3.1 mark upload as completed
		upload, err := tr.Uploads.Get(ctx, audioUploadID)

		if err != nil {
			return err
		}

		if err := upload.MarkCompleted(); err != nil {
			return err
		}

		if err := tr.Uploads.Save(ctx, upload); err != nil {
			return err
		}

		// 3.2 create new meeting with attached audio file
		meeting := domain.NewMeeting(data.UserID)
		meeting.SetAudioMetadata(domain.ObjectMetadata{
			Key:         audioObjectKey,
			ContentType: data.AudioContentType,
			Size:        uploadResult.Size,
			SHA256:      uploadResult.SHA256,
		})

		if err := tr.Meetings.Add(ctx, meeting); err != nil {
			return err
		}

		// 3.3 submit meeting audio for transcription
		params := dto.MeetingProcessParams{MeetingID: meeting.ID}
		if err := tr.Background.SubmitMeetingProcess(ctx, &params); err != nil {
			return err
		}

		meetingID = meeting.ID

		return nil
	})

	if err != nil {
		// cleanup is performed periodically in the background. (TODO)
		usecase.logger.WarnContext(ctx, "possible orphan object", "object_key", audioObjectKey)
		return dto.CreateMeetingResult{}, err
	}

	usecase.logger.InfoContext(ctx, "new meeting created", "meeting_id", meetingID)

	return dto.CreateMeetingResult{MeetingID: meetingID}, nil
}

func NewCreateMeetingUseCase(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
) *CreateMeetingUseCase {
	return &CreateMeetingUseCase{
		logger:  logger,
		uow:     uow,
		objects: objects,
	}
}
