package repository

import (
	"context"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/database/generated"
)

type PgxUserRepository struct {
	queries generated.Queries
}

// Add implements [interfaces.UserRepository].
func (repo *PgxUserRepository) Add(ctx context.Context, user *domain.User) error {
	err := repo.queries.InsertUser(ctx, generated.InsertUserParams{
		ID:           user.ID,
		Username:     user.Usename,
		PasswordHash: user.PasswordHash,
	})

	return mapError(err)
}

// Get implements [interfaces.UserRepository].
func (repo *PgxUserRepository) Get(ctx context.Context, id domain.UserID) (*domain.User, error) {
	data, err := repo.queries.SelectUser(ctx, id)

	if err != nil {
		return nil, mapError(err)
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
		return nil, mapError(err)
	}

	return &domain.User{
		ID:           data.ID,
		Usename:      data.Username,
		PasswordHash: data.PasswordHash,
	}, nil
}

var _ interfaces.UserRepository = (*PgxUserRepository)(nil)

func NewPgxUserRepository(db generated.DBTX) *PgxUserRepository {
	return &PgxUserRepository{queries: *generated.New(db)}
}
