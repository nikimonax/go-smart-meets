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
	logger *slog.Logger

	uow        interfaces.UnitOfWork
	objects    interfaces.ObjectStorage
	transcript interfaces.TranscriptionClient

	uploader *helper.Uploader
}

func (usecase *TranscribeMeetingUseCase) Execute(
	ctx context.Context,
	data dto.TranscribeMeeting,
) (errs error) {
	var meeting *domain.Meeting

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

	// 4. upload transcription and attach it to the meeting
	err = usecase.uploader.Upload(
		ctx,
		helper.UploadParams{
			ContentStream: transcriptionReader,
			ContentType:   "text/plain",
		},
		func(tr interfaces.Transactional, transcriptionMetadata domain.ObjectMetadata) error {
			meeting.SetTranscriptionMetadata(transcriptionMetadata)
			return tr.Meetings.Save(ctx, meeting)
		},
	)

	if err != nil {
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
		uploader:   helper.NewUploader(logger, uow, objects),
	}
}
