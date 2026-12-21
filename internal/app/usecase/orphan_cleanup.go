package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type OrphanCleanupUseCase struct {
	logger *slog.Logger

	objects     interfaces.ObjectStorage
	uploadsRepo interfaces.UploadRepository
	objectsRepo interfaces.ObjectRepository
}

func (usecase *OrphanCleanupUseCase) Execute(
	ctx context.Context,
	olderThan time.Duration,
) error {
	cutoff := time.Now().Add(-olderThan)

	var errs []error

	uploads, err := usecase.uploadsRepo.ListPendingBefore(ctx, cutoff)

	if err != nil {
		errs = append(errs, fmt.Errorf("list stale pending uploads: %w", err))
	} else {
		errs = append(errs, usecase.cleanupPendingUploads(ctx, uploads)...)
	}

	keys, err := usecase.objectsRepo.ListOrphanBefore(ctx, cutoff)

	if err != nil {
		errs = append(errs, fmt.Errorf("list orphan objects: %w", err))
	} else {
		errs = append(errs, usecase.cleanupOrphanObjects(ctx, keys)...)
	}

	return errors.Join(errs...)
}

func (usecase *OrphanCleanupUseCase) cleanupPendingUploads(
	ctx context.Context,
	uploads []*domain.ObjectUpload,
) (errs []error) {
	for _, upload := range uploads {
		err := usecase.objects.Delete(ctx, upload.Key)

		switch {
		case errors.Is(err, interfaces.ErrNotFound):
			usecase.logger.DebugContext(ctx, "the object of the stale pending upload is absent",
				"upload_id", upload.ID,
				"object_key", upload.Key,
			)

		case err != nil:
			errs = append(
				errs,
				fmt.Errorf("delete object %q of upload %v: %w", upload.Key, upload.ID, err),
			)

			usecase.logger.ErrorContext(ctx, "failed to delete stale pending upload object",
				"upload_id", upload.ID,
				"object_key", upload.Key,
				"error", err,
			)

			continue
		}

		if err := usecase.uploadsRepo.Delete(ctx, upload.ID); err != nil {
			errs = append(
				errs,
				fmt.Errorf("delete upload %v: %w", upload.ID, err),
			)

			usecase.logger.ErrorContext(ctx, "failed to delete stale pending upload",
				"upload_id", upload.ID,
				"object_key", upload.Key,
				"error", err,
			)

			continue
		}

		usecase.logger.InfoContext(ctx, "removed stale pending upload",
			"upload_id", upload.ID,
			"object_key", upload.Key,
		)
	}

	return errs
}

func (usecase *OrphanCleanupUseCase) cleanupOrphanObjects(
	ctx context.Context,
	keys []domain.ObjectKey,
) (errs []error) {
	for _, key := range keys {
		err := usecase.objects.Delete(ctx, key)

		switch {
		case errors.Is(err, interfaces.ErrNotFound):
			usecase.logger.DebugContext(ctx, "the orphan object is absent",
				"object_key", key,
			)

		case err != nil:
			errs = append(
				errs,
				fmt.Errorf("delete orphan object %q: %w", key, err),
			)

			usecase.logger.ErrorContext(ctx, "failed to delete orphan object",
				"object_key", key,
				"error", err,
			)

			continue
		}

		if err := usecase.objectsRepo.Delete(ctx, key); err != nil {
			errs = append(
				errs,
				fmt.Errorf("delete orphan object row %q: %w", key, err),
			)

			usecase.logger.ErrorContext(ctx, "failed to delete orphan object row",
				"object_key", key,
				"error", err,
			)

			continue
		}

		usecase.logger.InfoContext(ctx, "removed orphan object",
			"object_key", key,
		)
	}

	return errs
}

func NewOrphanCleanupUseCase(
	logger *slog.Logger,
	objects interfaces.ObjectStorage,
	uploadsRepo interfaces.UploadRepository,
	objectsRepo interfaces.ObjectRepository,
) *OrphanCleanupUseCase {
	return &OrphanCleanupUseCase{
		logger:      logger,
		objects:     objects,
		uploadsRepo: uploadsRepo,
		objectsRepo: objectsRepo,
	}
}
