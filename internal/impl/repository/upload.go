package repository

import (
	"context"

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
	return repo.queries.InsertUpload(ctx, generated.InsertUploadParams{
		ID:        upload.ID,
		ObjectKey: upload.Key,
		Status:    upload.Status,
		CreatedBy: upload.CreatedBy,
	})
}

// Get implements [interfaces.UploadRepository].
func (repo *PgxUploadRepository) Get(
	ctx context.Context,
	id domain.UploadID,
) (*domain.ObjectUpload, error) {
	data, err := repo.queries.SelectUpload(ctx, id)

	if err != nil {
		return nil, err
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
	return repo.queries.UpdateUpload(ctx, generated.UpdateUploadParams{
		ID:        upload.ID,
		ObjectKey: upload.Key,
		Status:    upload.Status,
		CreatedBy: upload.CreatedBy,
	})
}

var _ interfaces.UploadRepository = (*PgxUploadRepository)(nil)

func NewPgxUploadRepository(db generated.DBTX) *PgxUploadRepository {
	return &PgxUploadRepository{generated.New(db)}
}
