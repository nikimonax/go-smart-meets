package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

type OrphanCleanupUseCase struct {
	logger *slog.Logger

	objects interfaces.ObjectStorage
	uploads interfaces.UploadRepository
}

func (usecase *OrphanCleanupUseCase) Execute(
	ctx context.Context,
	olderThan time.Duration,
) error {
	uploads, err := usecase.uploads.ListPendingBefore(
		ctx,
		time.Now().Add(-olderThan),
	)

	if err != nil {
		return err
	}

	for _, upload := range uploads {
		if err := usecase.objects.Delete(ctx, upload.Key); err != nil {
			return err
		}

		if err := usecase.uploads.Delete(ctx, upload.ID); err != nil {
			return err
		}

		usecase.logger.InfoContext(ctx, "removed stale pending upload",
			"upload_id", upload.ID,
			"object_key", upload.Key,
		)
	}

	return nil
}

func NewOrphanCleanupUseCase(
	logger *slog.Logger,
	objects interfaces.ObjectStorage,
	uploads interfaces.UploadRepository,
) *OrphanCleanupUseCase {
	return &OrphanCleanupUseCase{
		logger:  logger,
		objects: objects,
		uploads: uploads,
	}
}
