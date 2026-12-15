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
	ErrNoTranscription = errors.New("meeting has no transcription")
)

type SummaryMeetingUseCase struct {
	logger *slog.Logger

	uow     interfaces.UnitOfWork
	objects interfaces.ObjectStorage
	summary interfaces.SummaryClient
}

func (usecase *SummaryMeetingUseCase) Execute(
	ctx context.Context,
	data dto.SummaryMeeting,
) (errs error) {
	var (
		summaryObjectKey = domain.NewObjectKey()
		summaryUploadID  domain.UploadID

		meeting *domain.Meeting
	)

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
	usecase.logger.InfoContext(ctx, "new summary upload", "upload_id", summaryUploadID)

	// 4. create summary upload
	err = usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		upload := domain.NewObjectUpload(summaryObjectKey)

		if err := tr.Uploads.Add(ctx, upload); err != nil {
			return err
		}

		summaryUploadID = upload.ID
		return nil
	})

	if err != nil {
		return err
	}

	// 5. upload to object storage
	uploadResult, err := usecase.objects.Upload(ctx, &dto.ObjectUploadParams{
		Key:           summaryObjectKey,
		ContentStream: summaryReader,
		ContentType:   "text/plain",
	})
	// TODO: verify sha256 after upload

	if err != nil {
		return err
	}

	usecase.logger.InfoContext(ctx, "summary upload done", "upload_id", summaryUploadID)

	// 6. attach summary to the meeting
	err = usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		// 6.1 mark upload as completed
		upload, err := tr.Uploads.Get(ctx, summaryUploadID)

		if err != nil {
			return err
		}

		if err := upload.MarkCompleted(); err != nil {
			return err
		}

		if err := tr.Uploads.Save(ctx, upload); err != nil {
			return err
		}

		// 6.2 add summary metadata
		meeting.SetSummaryMetadata(domain.ObjectMetadata{
			Key:         summaryObjectKey,
			ContentType: "text/plain",
			Size:        uploadResult.Size,
			SHA256:      uploadResult.SHA256,
		})

		return tr.Meetings.Save(ctx, meeting)
	})

	if err != nil {
		// cleanup is performed periodically in the background. (TODO)
		usecase.logger.WarnContext(ctx, "possible orphan object", "object_key", summaryObjectKey)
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
		logger:  logger,
		uow:     uow,
		objects: objects,
		summary: summary,
	}
}
