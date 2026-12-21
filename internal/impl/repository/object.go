package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/database/generated"
)

type PgxObjectRepository struct {
	queries *generated.Queries
}

// ListOrphanBefore implements [interfaces.ObjectRepository].
func (repo *PgxObjectRepository) ListOrphanBefore(
	ctx context.Context,
	before time.Time,
) ([]domain.ObjectKey, error) {
	keys, err := repo.queries.SelectOrphanObjectsBefore(
		ctx,
		pgtype.Timestamptz{
			Time:  before,
			Valid: true,
		},
	)

	if err != nil {
		return nil, mapError(err)
	}

	return keys, nil
}

// Delete implements [interfaces.ObjectRepository].
func (repo *PgxObjectRepository) Delete(
	ctx context.Context,
	key domain.ObjectKey,
) error {
	return mapError(repo.queries.DeleteObject(ctx, key))
}

var _ interfaces.ObjectRepository = (*PgxObjectRepository)(nil)

func NewPgxObjectRepository(db generated.DBTX) *PgxObjectRepository {
	return &PgxObjectRepository{generated.New(db)}
}
