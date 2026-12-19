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
	logger *slog.Logger

	uow     interfaces.UnitOfWork
	objects interfaces.ObjectStorage
	summary interfaces.SummaryClient

	uploader *helper.Uploader
}

func (usecase *SummaryMeetingUseCase) Execute(
	ctx context.Context,
	data dto.SummaryMeeting,
) (errs error) {
	var meeting *domain.Meeting

	// 1. get meeting
	err := usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		newMeeting, err := tr.Meetings.Get(ctx, data.MeetingID)

		if err != nil {
			return err
		}

		newMeeting.StartProcess(domain.MeetingProcessSummaryStep)

		if err := tr.Meetings.Save(ctx, newMeeting); err != nil {
			return err
		}

		meeting = newMeeting
		return nil
	})

	if err != nil {
		return err
	}

	if meeting.Attachments.Transcription == nil {
		return ErrNoTranscription
	}

	usecase.logger.InfoContext(
		ctx,
		"new summary",
		"transcription_key", meeting.Attachments.Transcription.Key,
	)

	// 2. download meeting transcription
	downloadResult, err := usecase.objects.Download(ctx, &dto.ObjectDownloadParams{
		Key: meeting.Attachments.Transcription.Key,
	})

	if err != nil {
		return err
	}

	defer func() { errs = errors.Join(errs, downloadResult.Body.Close()) }()

	// 3. summary transcription
	summaryReader, err := usecase.summary.Summary(ctx, downloadResult.Body)

	if err != nil {
		return err
	}

	defer func() { errs = errors.Join(errs, summaryReader.Close()) }()

	usecase.logger.InfoContext(
		ctx,
		"summary done",
		"transcription_key", meeting.Attachments.Transcription.Key,
	)

	// 4. upload summary and attach it to the meeting
	err = usecase.uploader.Upload(
		ctx,
		helper.UploadParams{
			ContentStream: summaryReader,
			ContentType:   "text/plain",
		},
		func(tr interfaces.Transactional, summaryMetadata domain.ObjectMetadata) error {
			meeting.SetSummaryMetadata(summaryMetadata)
			return tr.Meetings.Save(ctx, meeting)
		},
	)

	if err != nil {
		return err
	}

	usecase.logger.InfoContext(ctx, "meeting summarized", "meeting_id", meeting.ID)

	return nil
}

func NewSummaryMeetingUseCase(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
	summary interfaces.SummaryClient,
) *SummaryMeetingUseCase {
	return &SummaryMeetingUseCase{
		logger:   logger,
		uow:      uow,
		objects:  objects,
		summary:  summary,
		uploader: helper.NewUploader(logger, uow, objects),
	}
}
