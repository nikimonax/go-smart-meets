package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

type RefreshUserUseCase struct {
	logger *slog.Logger

	tokens       interfaces.TokenIssuer
	refreshToken interfaces.RefreshTokenStore
}

func (usecase *RefreshUserUseCase) Execute(
	ctx context.Context,
	refreshToken string,
) (dto.LoginUserResult, error) {
	if refreshToken == "" {
		return dto.LoginUserResult{}, ErrInvalidRefreshToken
	}

	userID, err := usecase.refreshToken.Get(ctx, refreshToken)

	if err != nil {
		if errors.Is(err, interfaces.ErrNotFound) {
			return dto.LoginUserResult{}, ErrInvalidRefreshToken
		}

		return dto.LoginUserResult{}, err
	}

	if err := usecase.refreshToken.Delete(ctx, refreshToken); err != nil {
		return dto.LoginUserResult{}, err
	}

	pair, err := usecase.tokens.Issue(ctx, userID)

	if err != nil {
		return dto.LoginUserResult{}, err
	}

	if err := usecase.refreshToken.Save(
		ctx,
		pair.RefreshToken,
		userID,
		usecase.tokens.RefreshTokenTTL(),
	); err != nil {
		return dto.LoginUserResult{}, err
	}

	usecase.logger.InfoContext(ctx, "user tokens refreshed", "user_id", userID)

	return dto.LoginUserResult(pair), nil
}

func NewRefreshUserUseCase(
	logger *slog.Logger,
	tokens interfaces.TokenIssuer,
	refreshToken interfaces.RefreshTokenStore,
) *RefreshUserUseCase {
	return &RefreshUserUseCase{
		logger:       logger,
		tokens:       tokens,
		refreshToken: refreshToken,
	}
}
