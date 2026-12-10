package usecase

import (
	"context"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type RegisterUserUseCase struct {
	logger *slog.Logger

	password interfaces.PasswordSecurity
	users    interfaces.UserRepository
}

func (usecase *RegisterUserUseCase) Execute(
	ctx context.Context,
	data dto.RegisterUser,
) (dto.RegisterUserResult, error) {
	if err := usecase.password.CheckStrength(data.Password); err != nil {
		return dto.RegisterUserResult{}, err
	}

	hash, err := usecase.password.CalculateHash(data.Password)

	if err != nil {
		return dto.RegisterUserResult{}, err
	}

	user := domain.NewUser(data.Username, hash)

	// TODO: handle somehow user already registered
	if err := usecase.users.Add(ctx, user); err != nil {
		return dto.RegisterUserResult{}, err
	}

	return dto.RegisterUserResult{UserID: user.ID}, nil
}

func NewRegisterUserUseCase(
	logger *slog.Logger,
	password interfaces.PasswordSecurity,
	users interfaces.UserRepository,
) *RegisterUserUseCase {
	return &RegisterUserUseCase{
		logger:   logger,
		password: password,
		users:    users,
	}
}
