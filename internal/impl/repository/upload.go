package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/database/generated"
)

type PgxUploadRepository struct {
	queries *generated.Queries
}

// Add implements [interfaces.UploadRepository].
func (repo *PgxUploadRepository) Add(
	ctx context.Context,
	upload *domain.ObjectUpload,
) error {
	err := repo.queries.InsertUpload(ctx, generated.InsertUploadParams{
		ID:        upload.ID,
		ObjectKey: upload.Key,
		Status:    upload.Status,
		CreatedBy: upload.CreatedBy,
	})

	return mapError(err)
}

// Get implements [interfaces.UploadRepository].
func (repo *PgxUploadRepository) Get(
	ctx context.Context,
	id domain.UploadID,
) (*domain.ObjectUpload, error) {
	data, err := repo.queries.SelectUpload(ctx, id)

	if err != nil {
		return nil, mapError(err)
	}

	return &domain.ObjectUpload{
		ID:        data.ID,
		Key:       data.ObjectKey,
		Status:    data.Status,
		CreatedBy: data.CreatedBy,
		CreatedAt: data.CreatedAt.Time,
	}, nil
}

// Save implements [interfaces.UploadRepository].
func (repo *PgxUploadRepository) Save(
	ctx context.Context,
	upload *domain.ObjectUpload,
) error {
	err := repo.queries.UpdateUpload(ctx, generated.UpdateUploadParams{
		ID:        upload.ID,
		ObjectKey: upload.Key,
		Status:    upload.Status,
		CreatedBy: upload.CreatedBy,
	})

	return mapError(err)
}

// ListPendingBefore implements [interfaces.UploadRepository].
func (repo *PgxUploadRepository) ListPendingBefore(
	ctx context.Context,
	before time.Time,
) ([]*domain.ObjectUpload, error) {
	rows, err := repo.queries.SelectPendingUploadsBefore(
		ctx,
		generated.SelectPendingUploadsBeforeParams{
			Status: domain.UploadPending,
			CreatedAt: pgtype.Timestamptz{
				Time:  before,
				Valid: true,
			},
		},
	)

	if err != nil {
		return nil, mapError(err)
	}

	uploads := make([]*domain.ObjectUpload, 0, len(rows))

	for _, data := range rows {
		uploads = append(uploads, &domain.ObjectUpload{
			ID:        data.ID,
			Key:       data.ObjectKey,
			Status:    data.Status,
			CreatedBy: data.CreatedBy,
			CreatedAt: data.CreatedAt.Time,
		})
	}

	return uploads, nil
}

// Delete implements [interfaces.UploadRepository].
func (repo *PgxUploadRepository) Delete(
	ctx context.Context,
	id domain.UploadID,
) error {
	return mapError(repo.queries.DeleteUpload(ctx, id))
}

var _ interfaces.UploadRepository = (*PgxUploadRepository)(nil)

func NewPgxUploadRepository(db generated.DBTX) *PgxUploadRepository {
	return &PgxUploadRepository{generated.New(db)}
}
