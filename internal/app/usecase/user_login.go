package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

type LoginUserUseCase struct {
	logger *slog.Logger

	password     interfaces.PasswordSecurity
	users        interfaces.UserRepository
	tokens       interfaces.TokenIssuer
	refreshToken interfaces.RefreshTokenStore
}

func (usecase *LoginUserUseCase) Execute(
	ctx context.Context,
	data dto.LoginUser,
) (dto.LoginUserResult, error) {
	user, err := usecase.users.GetByUsername(ctx, data.Username)

	if err != nil {
		if errors.Is(err, interfaces.ErrNotFound) {
			return dto.LoginUserResult{}, ErrInvalidCredentials
		}

		return dto.LoginUserResult{}, err
	}

	valid, err := usecase.password.Verify(data.Password, user.PasswordHash)

	if err != nil {
		return dto.LoginUserResult{}, err
	}

	if !valid {
		return dto.LoginUserResult{}, ErrInvalidCredentials
	}

	pair, err := usecase.tokens.Issue(ctx, user.ID)

	if err != nil {
		return dto.LoginUserResult{}, err
	}

	if err := usecase.refreshToken.Save(
		ctx,
		pair.RefreshToken,
		user.ID,
		usecase.tokens.RefreshTokenTTL(),
	); err != nil {
		return dto.LoginUserResult{}, err
	}

	return dto.LoginUserResult{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
	}, nil
}

func NewLoginUserUseCase(
	logger *slog.Logger,
	password interfaces.PasswordSecurity,
	users interfaces.UserRepository,
	tokens interfaces.TokenIssuer,
	refreshToken interfaces.RefreshTokenStore,
) *LoginUserUseCase {
	return &LoginUserUseCase{
		logger:       logger,
		password:     password,
		users:        users,
		tokens:       tokens,
		refreshToken: refreshToken,
	}
}
