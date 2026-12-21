package helper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"strings"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

var (
	ErrChecksumMismatch = errors.New("content sha256 checksum mismatch")

	ErrInvalidContentType          = errors.New("invalid content type")
	ErrUnsupportedAudioContentType = errors.New("unsupported audio content type")
	ErrContentTypeMismatch         = errors.New("content does not match the declared content type")
	ErrUploadTooLarge              = errors.New("content exceeds the upload size limit")
)

type UploaderConfig struct {
	MaxSize int64
}

type Uploader struct {
	config UploaderConfig
	logger *slog.Logger

	uow      interfaces.UnitOfWork
	objects  interfaces.ObjectStorage
	detector interfaces.ContentTypeDetector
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
		objectKey = domain.NewAttachmentKey()
		uploadID  domain.UploadID
	)

	// 1. validate the declared content type and prepare the content stream
	content, err := uploader.prepareContent(ctx, params)

	if err != nil {
		return err
	}

	// 2. create new upload
	err = uploader.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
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

	// 3. upload to object storage
	uploadResult, err := uploader.objects.Upload(ctx, &dto.ObjectUploadParams{
		Key:           objectKey,
		ContentStream: content,
		ContentType:   params.ContentType,
	})
	if err != nil {
		return err
	}

	// 3.1. verify the checksum computed by the client, if provided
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

	// 4. mark upload as completed and attach it to the meeting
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

// prepareContent validates the declared content type and returns a
// reader yielding the full content: the returned reader enforces the
// configured size limit, and the content is verified to match the
// declared audio content type by inspecting the leading bytes of the
// stream.
func (uploader *Uploader) prepareContent(
	ctx context.Context,
	params UploadParams,
) (io.Reader, error) {
	base, _, err := mime.ParseMediaType(params.ContentType)

	if err != nil || !strings.Contains(base, "/") {
		return nil, fmt.Errorf("%w: %q", ErrInvalidContentType, params.ContentType)
	}

	if strings.HasPrefix(base, "audio/") &&
		!domain.IsSupportedAudioContentType(base) {
		return nil, fmt.Errorf(
			"%w: %q, allowed: %q",
			ErrUnsupportedAudioContentType,
			params.ContentType,
			domain.SupportedAudioContentTypes,
		)
	}

	content := params.ContentStream

	if uploader.config.MaxSize > 0 {
		content = LimitReader(content, uploader.config.MaxSize)
	}

	detectedType, sniffed, err := uploader.detector.Detect(content)

	if err != nil {
		return nil, fmt.Errorf("detect content type: %w", err)
	}

	content = sniffed

	if strings.HasPrefix(base, "audio/") &&
		!uploader.detector.Match(detectedType, params.ContentType) {
		return nil, fmt.Errorf(
			"%w: declared %q, detected %q",
			ErrContentTypeMismatch,
			params.ContentType,
			detectedType,
		)
	}

	uploader.logger.DebugContext(ctx, "content type detected",
		"declared", params.ContentType,
		"detected", detectedType,
	)

	return content, nil
}

// LimitReader returns a reader that reads at most limit bytes from
// reader. Once the content continues beyond the limit, reads fail
// with [ErrUploadTooLarge]. An upload of exactly limit bytes is
// allowed. A non-positive limit disables it.
func LimitReader(reader io.Reader, limit int64) io.Reader {
	if limit <= 0 {
		return reader
	}

	return &limitReader{reader: reader, remaining: limit}
}

// limitReader is an [io.Reader] that enforces an upload size limit.
type limitReader struct {
	reader    io.Reader
	remaining int64
	exceeded  bool
}

// Read implements [io.Reader].
func (reader *limitReader) Read(p []byte) (int, error) {
	if reader.exceeded {
		return 0, ErrUploadTooLarge
	}

	if int64(len(p)) > reader.remaining {
		p = p[:reader.remaining]
	}

	n, err := reader.reader.Read(p)
	reader.remaining -= int64(n)

	if err == nil && reader.remaining == 0 {
		// The limit is reached. Read one more byte to tell an upload of
		// exactly the limit size apart from an upload that continues
		// beyond it.
		var probe [1]byte

		if m, probeErr := reader.reader.Read(probe[:]); m > 0 {
			reader.exceeded = true
			return n, ErrUploadTooLarge
		} else if probeErr != nil && !errors.Is(probeErr, io.EOF) {
			return n, probeErr
		}
	}

	return n, err
}

func NewUploader(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
	detector interfaces.ContentTypeDetector,
	config UploaderConfig,
) *Uploader {
	return &Uploader{
		config:   config,
		logger:   logger,
		uow:      uow,
		objects:  objects,
		detector: detector,
	}
}
