package interfaces

import (
	"context"

	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type PasswordSecurity interface {
	CheckStrength(password string) error
	CalculateHash(password string) (string, error)
	Verify(password, passwordHash string) (bool, error)
}

type UserRepository interface {
	Add(ctx context.Context, user *domain.User) error
	Get(ctx context.Context, id domain.UserID) (*domain.User, error)
}
