package helper

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

var ErrChecksumMismatch = errors.New("content sha256 checksum mismatch")

type Uploader struct {
	logger *slog.Logger

	uow     interfaces.UnitOfWork
	objects interfaces.ObjectStorage
}

type UploadParams struct {
	CreatedBy *domain.UserID

	ContentStream io.Reader
	ContentType   string

	ExpectedSHA256 *string
}

func (uploader *Uploader) Upload(
	ctx context.Context,
	params UploadParams,
	attach func(
		tr interfaces.Transactional,
		metadata domain.ObjectMetadata,
	) error,
) error {
	var (
		objectKey = domain.NewObjectKey()
		uploadID  domain.UploadID
	)

	// 1. create new upload
	err := uploader.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		upload := domain.NewObjectUpload(objectKey)

		if params.CreatedBy != nil {
			upload = domain.NewUserObjectUpload(objectKey, *params.CreatedBy)
		}

		if err := tr.Uploads.Add(ctx, upload); err != nil {
			return err
		}

		uploadID = upload.ID
		return nil
	})

	if err != nil {
		return err
	}

	uploader.logger.InfoContext(ctx, "new upload", "upload_id", uploadID)

	// 2. upload to object storage
	uploadResult, err := uploader.objects.Upload(ctx, &dto.ObjectUploadParams{
		Key:           objectKey,
		ContentStream: params.ContentStream,
		ContentType:   params.ContentType,
	})
	if err != nil {
		return err
	}

	// 2.1. verify the checksum computed by the client, if provided
	if params.ExpectedSHA256 != nil &&
		!strings.EqualFold(uploadResult.SHA256, *params.ExpectedSHA256) {
		uploader.logger.WarnContext(ctx, "checksum mismatch",
			"upload_id", uploadID,
			"expected", *params.ExpectedSHA256,
			"actual", uploadResult.SHA256,
		)

		return ErrChecksumMismatch
	}

	uploader.logger.InfoContext(ctx, "upload done", "upload_id", uploadID)

	// 3. mark upload as completed and attach it to the meeting
	err = uploader.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		upload, err := tr.Uploads.Get(ctx, uploadID)

		if err != nil {
			return err
		}

		if err := upload.MarkCompleted(); err != nil {
			return err
		}

		if err := tr.Uploads.Save(ctx, upload); err != nil {
			return err
		}

		return attach(tr, domain.ObjectMetadata{
			Key:         objectKey,
			ContentType: params.ContentType,
			Size:        uploadResult.Size,
			SHA256:      uploadResult.SHA256,
		})
	})

	if err != nil {
		// cleanup is performed periodically in the background.
		uploader.logger.WarnContext(ctx, "possible orphan object", "object_key", objectKey)
		return err
	}

	return nil
}

func NewUploader(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
) *Uploader {
	return &Uploader{
		logger:  logger,
		uow:     uow,
		objects: objects,
	}
}
