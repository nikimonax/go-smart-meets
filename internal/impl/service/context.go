package service

import (
	"context"
	"errors"

	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type userIDKey struct{}

func WithUserID(ctx context.Context, id domain.UserID) context.Context {
	return context.WithValue(ctx, userIDKey{}, id)
}

func UserIDFromContext(ctx context.Context) (domain.UserID, error) {
	id, ok := ctx.Value(userIDKey{}).(domain.UserID)

	if !ok {
		return domain.UserID{}, ErrUnauthenticated
	}

	return id, nil
}

var ErrUnauthenticated = errors.New("no authenticated user in context")
