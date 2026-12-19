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

// Execute revokes the refresh token, so it can no longer be used
// to obtain fresh token pairs. Revoking an unknown token is not an
// error: logout is idempotent.
func (usecase *LogoutUserUseCase) Execute(
	ctx context.Context,
	refreshToken string,
) error {
	if refreshToken == "" {
		return ErrInvalidRefreshToken
	}

	if err := usecase.refreshToken.Delete(ctx, refreshToken); err != nil {
		if errors.Is(err, interfaces.ErrNotFound) {
			return nil
		}

		return err
	}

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
