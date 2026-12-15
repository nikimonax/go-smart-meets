package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

var (
	ErrNoAudio = errors.New("meeting has no audio")
)

type TranscribeMeetingUseCase struct {
	logger *slog.Logger

	uow        interfaces.UnitOfWork
	objects    interfaces.ObjectStorage
	transcript interfaces.TranscriptionClient
}

func (usecase *TranscribeMeetingUseCase) Execute(
	ctx context.Context,
	data dto.TranscribeMeeting,
) (errs error) {
	var (
		transcriptionObjectKey = domain.NewObjectKey()
		transcriptionUploadID  domain.UploadID

		meeting *domain.Meeting
	)

	// 1. get meeting
	err := usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		newMeeting, err := tr.Meetings.Get(ctx, data.MeetingID)

		if err != nil {
			return err
		}

		newMeeting.StartProcess(domain.MeetingProcessTranscribeStep)

		if err := tr.Meetings.Save(ctx, newMeeting); err != nil {
			return err
		}

		meeting = newMeeting
		return nil
	})

	if err != nil {
		return err
	}

	if meeting.Attachments.Audio == nil {
		return ErrNoAudio
	}

	usecase.logger.InfoContext(
		ctx,
		"new audio transcription",
		"audio_key",
		meeting.Attachments.Audio.Key,
	)

	// 2. download meeting audio
	downloadResult, err := usecase.objects.Download(ctx, &dto.ObjectDownloadParams{
		Key: meeting.Attachments.Audio.Key,
	})

	if err != nil {
		return err
	}

	defer func() { errs = errors.Join(errs, downloadResult.Body.Close()) }()

	// 3. transcribe audio
	transcriptionReader, err := usecase.transcript.Transcribe(ctx, downloadResult.Body)

	if err != nil {
		return err
	}

	defer func() { errs = errors.Join(errs, transcriptionReader.Close()) }()

	usecase.logger.InfoContext(
		ctx,
		"transcription done",
		"audio_key",
		meeting.Attachments.Audio.Key,
	)
	usecase.logger.InfoContext(ctx, "new transcription upload", "upload_id", transcriptionUploadID)

	// 4. create transcription upload
	err = usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		upload := domain.NewObjectUpload(transcriptionObjectKey)

		if err := tr.Uploads.Add(ctx, upload); err != nil {
			return err
		}

		transcriptionUploadID = upload.ID
		return nil
	})

	if err != nil {
		return err
	}

	// 5. upload to object storage
	uploadResult, err := usecase.objects.Upload(ctx, &dto.ObjectUploadParams{
		Key:           transcriptionObjectKey,
		ContentStream: transcriptionReader,
		ContentType:   "text/plain",
	})
	// TODO: verify sha256 after upload

	if err != nil {
		return err
	}

	usecase.logger.InfoContext(ctx, "transcription upload done", "upload_id", transcriptionUploadID)

	// 6. attach transcription to the meeting
	err = usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		// 6.1 mark upload as completed
		upload, err := tr.Uploads.Get(ctx, transcriptionUploadID)

		if err != nil {
			return err
		}

		if err := upload.MarkCompleted(); err != nil {
			return err
		}

		if err := tr.Uploads.Save(ctx, upload); err != nil {
			return err
		}

		// 6.2 add transcription metadata
		meeting.SetTranscriptionMetadata(domain.ObjectMetadata{
			Key:         transcriptionObjectKey,
			ContentType: "text/plain",
			Size:        uploadResult.Size,
			SHA256:      uploadResult.SHA256,
		})

		return tr.Meetings.Save(ctx, meeting)
	})

	if err != nil {
		// cleanup is performed periodically in the background. (TODO)
		usecase.logger.WarnContext(
			ctx,
			"possible orphan object",
			"object_key", transcriptionObjectKey,
		)
		return err
	}

	usecase.logger.InfoContext(ctx, "meeting transcribed", "meeting_id", meeting.ID)

	return nil
}

func NewTranscribeMeetingUseCase(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
	transcript interfaces.TranscriptionClient,
) *TranscribeMeetingUseCase {
	return &TranscribeMeetingUseCase{
		logger:     logger,
		uow:        uow,
		objects:    objects,
		transcript: transcript,
	}
}
