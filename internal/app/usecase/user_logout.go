package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

type LogoutUserUseCase struct {
	logger *slog.Logger

	refreshToken interfaces.RefreshTokenStore
}

func (usecase *LogoutUserUseCase) Execute(
	ctx context.Context,
	refreshToken string,
) error {
	if refreshToken == "" {
		return ErrInvalidRefreshToken
	}

	userID, err := usecase.refreshToken.Get(ctx, refreshToken)

	if err != nil {
		if errors.Is(err, interfaces.ErrNotFound) {
			usecase.logger.DebugContext(ctx, "logout of unknown refresh token")

			return nil
		}

		return err
	}

	if err := usecase.refreshToken.Delete(ctx, refreshToken); err != nil && !errors.Is(err, interfaces.ErrNotFound) {
		return err
	}

	usecase.logger.InfoContext(ctx, "user logged out", "user_id", userID)

	return nil
}

func NewLogoutUserUseCase(
	logger *slog.Logger,
	refreshToken interfaces.RefreshTokenStore,
) *LogoutUserUseCase {
	return &LogoutUserUseCase{
		logger:       logger,
		refreshToken: refreshToken,
	}
}
