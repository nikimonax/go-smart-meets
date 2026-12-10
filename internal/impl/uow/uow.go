package uow

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

type Factories struct {
	Uploads    func(pgx.Tx) interfaces.UploadRepository
	Meetings   func(pgx.Tx) interfaces.MeetingRepository
	Background func(pgx.Tx) interfaces.Background
}

type PgxUnitOfWork struct {
	pool      *pgxpool.Pool
	factories Factories
}

// RunInTx implements [interfaces.UnitOfWork].
func (uow *PgxUnitOfWork) RunInTx(
	ctx context.Context,
	fn func(interfaces.Transactional) error,
) error {
	return pgx.BeginFunc(ctx, uow.pool, func(tx pgx.Tx) error {
		return fn(interfaces.Transactional{
			Uploads:    uow.factories.Uploads(tx),
			Meetings:   uow.factories.Meetings(tx),
			Background: uow.factories.Background(tx),
		})
	})
}

var _ interfaces.UnitOfWork = (*PgxUnitOfWork)(nil)

func NewPgxUnitOfWork(pool *pgxpool.Pool, factories Factories) *PgxUnitOfWork {
	return &PgxUnitOfWork{
		pool:      pool,
		factories: factories,
	}
}
