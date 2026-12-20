package helper

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"

	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type AttachmentProcessConfig struct {
	Step domain.MeetingProcessStep

	ContentType string

	ErrNoSource error

	Source func(
		meeting *domain.Meeting,
	) *domain.ObjectMetadata

	Transform func(
		ctx context.Context,
		source io.Reader,
	) (io.ReadCloser, error)

	OnResult func(
		ctx context.Context,
		meeting *domain.Meeting,
		result io.Reader,
	) (io.Reader, error)

	Attach func(
		meeting *domain.Meeting,
		metadata domain.ObjectMetadata,
	)
}

type AttachmentProcessor struct {
	logger *slog.Logger

	config AttachmentProcessConfig

	uow     interfaces.UnitOfWork
	objects interfaces.ObjectStorage

	uploader *Uploader
}

func NewAttachmentProcessor(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
	detector interfaces.ContentTypeDetector,
	uploaderConfig UploaderConfig,
	config AttachmentProcessConfig,
) *AttachmentProcessor {
	return &AttachmentProcessor{
		logger:   logger,
		config:   config,
		uow:      uow,
		objects:  objects,
		uploader: NewUploader(logger, uow, objects, detector, uploaderConfig),
	}
}

func (processor *AttachmentProcessor) Execute(
	ctx context.Context,
	meetingID domain.MeetingID,
) (errs error) {
	var meeting *domain.Meeting

	// 1. get meeting
	err := processor.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		newMeeting, err := tr.Meetings.Get(ctx, meetingID)

		if err != nil {
			return err
		}

		newMeeting.StartProcess(processor.config.Step)

		if err := tr.Meetings.Save(ctx, newMeeting); err != nil {
			return err
		}

		meeting = newMeeting
		return nil
	})

	if err != nil {
		return err
	}

	source := processor.config.Source(meeting)

	if source == nil {
		return processor.config.ErrNoSource
	}

	processor.logger.InfoContext(
		ctx,
		"new attachment process",
		"step", processor.config.Step,
		"source_key", source.Key,
	)

	// 2. download source attachment
	downloadResult, err := processor.objects.Download(ctx, &dto.ObjectDownloadParams{
		Key: source.Key,
	})

	if err != nil {
		return err
	}

	defer func() { errs = errors.Join(errs, downloadResult.Body.Close()) }()

	// 3. transform source attachment
	transformed, err := processor.config.Transform(ctx, downloadResult.Body)

	if err != nil {
		return err
	}

	defer func() { errs = errors.Join(errs, transformed.Close()) }()

	result := io.Reader(transformed)

	// 4. post-process the transform result, if needed
	if processor.config.OnResult != nil {
		result, err = processor.config.OnResult(ctx, meeting, result)

		if err != nil {
			return err
		}
	}

	processor.logger.InfoContext(
		ctx,
		"attachment transform done",
		"step", processor.config.Step,
		"source_key", source.Key,
	)

	// 5. upload result and attach it to the meeting
	err = processor.uploader.Upload(
		ctx,
		UploadParams{
			ContentStream: result,
			ContentType:   processor.config.ContentType,
		},
		func(tr interfaces.Transactional, resultMetadata domain.ObjectMetadata) error {
			processor.config.Attach(meeting, resultMetadata)
			return tr.Meetings.Save(ctx, meeting)
		},
	)

	if err != nil {
		return err
	}

	processor.logger.InfoContext(
		ctx,
		"meeting attachment processed",
		"step", processor.config.Step,
		"meeting_id", meeting.ID,
	)

	return nil
}
