package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/database/generated"
)

type PgxUserRepository struct {
	queries generated.Queries
}

// Add implements [interfaces.UserRepository].
func (repo *PgxUserRepository) Add(ctx context.Context, user *domain.User) error {
	return repo.queries.InsertUser(ctx, generated.InsertUserParams{
		ID:           user.ID,
		Username:     user.Usename,
		PasswordHash: user.PasswordHash,
	})
}

// Get implements [interfaces.UserRepository].
func (repo *PgxUserRepository) Get(ctx context.Context, id domain.UserID) (*domain.User, error) {
	data, err := repo.queries.SelectUser(ctx, id)

	if err != nil {
		return nil, repo.mapError(err)
	}

	return &domain.User{
		ID:           data.ID,
		Usename:      data.Username,
		PasswordHash: data.PasswordHash,
	}, nil
}

// GetByUsername implements [interfaces.UserRepository].
func (repo *PgxUserRepository) GetByUsername(
	ctx context.Context,
	username string,
) (*domain.User, error) {
	data, err := repo.queries.SelectUserByUsername(ctx, username)

	if err != nil {
		return nil, repo.mapError(err)
	}

	return &domain.User{
		ID:           data.ID,
		Usename:      data.Username,
		PasswordHash: data.PasswordHash,
	}, nil
}

func (repo *PgxUserRepository) mapError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return interfaces.ErrNotFound
	}

	return err
}

var _ interfaces.UserRepository = (*PgxUserRepository)(nil)

func NewPgxUserRepository(db generated.DBTX) *PgxUserRepository {
	return &PgxUserRepository{queries: *generated.New(db)}
}
