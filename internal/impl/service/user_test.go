package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	userv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/user/v1"
	"github.com/nikimonax/go-smart-meets/internal/testing/mock"
)

type userDeps struct {
	password *mock.MoqPasswordSecurity
	users    *mock.MoqUserRepository
	tokens   *mock.MoqTokenIssuer
	store    *mock.MoqRefreshTokenStore
}

func newUserDeps() *userDeps {
	return &userDeps{
		password: &mock.MoqPasswordSecurity{},
		users:    &mock.MoqUserRepository{},
		tokens:   &mock.MoqTokenIssuer{},
		store:    &mock.MoqRefreshTokenStore{},
	}
}

func (deps *userDeps) service() *UserService {
	return NewUserService(
		usecase.NewRegisterUserUseCase(testLogger(), deps.password, deps.users),
		usecase.NewLoginUserUseCase(
			testLogger(),
			deps.password,
			deps.users,
			deps.tokens,
			deps.store,
		),
		usecase.NewRefreshUserUseCase(testLogger(), deps.tokens, deps.store),
		usecase.NewLogoutUserUseCase(testLogger(), deps.store),
	)
}

func TestUserServiceRegister(t *testing.T) {
	t.Parallel()

	t.Run("creates the user and returns its id", func(t *testing.T) {
		t.Parallel()

		deps := newUserDeps()

		var created *domain.User
		deps.password.CheckStrengthFunc = func(string) error { return nil }
		deps.password.CalculateHashFunc = func(password string) (string, error) {
			return "hash:" + password, nil
		}
		deps.users.AddFunc = func(_ context.Context, user *domain.User) error {
			clone := *user
			created = &clone
			return nil
		}

		res, err := deps.service().Register(t.Context(), userv1.RegisterRequest_builder{
			Username: "alice",
			Password: "strong-password",
		}.Build())

		require.NoError(t, err)
		require.NotNil(t, created)
		assert.Equal(t, created.ID.String(), res.GetUserId())
		assert.Equal(t, "alice", created.Usename)
		assert.Equal(t, "hash:strong-password", created.PasswordHash)
	})

	t.Run("weak password is invalid argument", func(t *testing.T) {
		t.Parallel()

		deps := newUserDeps()
		deps.password.CheckStrengthFunc = func(string) error {
			return errors.New("too short")
		}

		_, err := deps.service().Register(t.Context(), userv1.RegisterRequest_builder{
			Username: "alice",
			Password: "weak",
		}.Build())

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Contains(t, message, usecase.ErrWeakPassword.Error())
	})

	t.Run("taken username is already exists", func(t *testing.T) {
		t.Parallel()

		deps := newUserDeps()
		deps.password.CheckStrengthFunc = func(string) error { return nil }
		deps.password.CalculateHashFunc = func(string) (string, error) { return "hash", nil }
		deps.users.AddFunc = func(context.Context, *domain.User) error {
			return interfaces.ErrAlreadyExists
		}

		_, err := deps.service().Register(t.Context(), userv1.RegisterRequest_builder{
			Username: "alice",
			Password: "strong-password",
		}.Build())

		requireStatus(t, err, codes.AlreadyExists)
	})

	t.Run("internal errors are masked", func(t *testing.T) {
		t.Parallel()

		deps := newUserDeps()
		deps.password.CheckStrengthFunc = func(string) error { return nil }
		deps.password.CalculateHashFunc = func(string) (string, error) { return "hash", nil }
		deps.users.AddFunc = func(context.Context, *domain.User) error {
			return errors.New("database is down")
		}

		_, err := deps.service().Register(t.Context(), userv1.RegisterRequest_builder{
			Username: "alice",
			Password: "strong-password",
		}.Build())

		message := requireStatus(t, err, codes.Internal)
		assert.Equal(t, "internal server error", message)
	})
}

func TestUserServiceLogin(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()

	newDeps := func() *userDeps {
		deps := newUserDeps()
		deps.users.GetByUsernameFunc = func(_ context.Context, username string) (*domain.User, error) {
			if username != "alice" {
				return nil, interfaces.ErrNotFound
			}

			return &domain.User{
				ID:           user,
				Usename:      username,
				PasswordHash: "hash:secret",
			}, nil
		}
		deps.password.VerifyFunc = func(password, hash string) (bool, error) {
			return hash == "hash:"+password, nil
		}
		deps.tokens.IssueFunc = func(_ context.Context, issued domain.UserID) (dto.TokenPair, error) {
			assert.Equal(t, user, issued)

			return dto.TokenPair{AccessToken: "access", RefreshToken: "refresh"}, nil
		}
		deps.tokens.RefreshTokenTTLFunc = func() time.Duration { return time.Hour }

		return deps
	}

	t.Run("returns the token pair", func(t *testing.T) {
		t.Parallel()

		deps := newDeps()

		var savedToken string
		var savedUser domain.UserID
		deps.store.SaveFunc = func(
			_ context.Context,
			token string,
			userID domain.UserID,
			_ time.Duration,
		) error {
			savedToken = token
			savedUser = userID
			return nil
		}

		res, err := deps.service().Login(t.Context(), userv1.LoginRequest_builder{
			Username: "alice",
			Password: "secret",
		}.Build())

		require.NoError(t, err)
		assert.Equal(t, "access", res.GetAccessToken())
		assert.Equal(t, "refresh", res.GetRefreshToken())
		assert.Equal(t, "refresh", savedToken)
		assert.Equal(t, user, savedUser)
	})

	t.Run("wrong password is unauthenticated", func(t *testing.T) {
		t.Parallel()

		_, err := newDeps().service().Login(t.Context(), userv1.LoginRequest_builder{
			Username: "alice",
			Password: "wrong",
		}.Build())

		message := requireStatus(t, err, codes.Unauthenticated)
		assert.Equal(t, usecase.ErrInvalidCredentials.Error(), message)
	})

	t.Run("unknown user is unauthenticated", func(t *testing.T) {
		t.Parallel()

		_, err := newDeps().service().Login(t.Context(), userv1.LoginRequest_builder{
			Username: "bob",
			Password: "secret",
		}.Build())

		requireStatus(t, err, codes.Unauthenticated)
	})
}

func TestUserServiceRefresh(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()

	newDeps := func() (*userDeps, *[]string) {
		deps := newUserDeps()

		var taken []string
		deps.store.TakeFunc = func(_ context.Context, token string) (domain.UserID, error) {
			if token != "known-refresh-token" {
				return domain.UserID{}, interfaces.ErrNotFound
			}

			taken = append(taken, token)

			return user, nil
		}
		deps.tokens.IssueFunc = func(context.Context, domain.UserID) (dto.TokenPair, error) {
			return dto.TokenPair{AccessToken: "new-access", RefreshToken: "new-refresh"}, nil
		}
		deps.tokens.RefreshTokenTTLFunc = func() time.Duration { return time.Hour }

		return deps, &taken
	}

	t.Run("rotates the token pair", func(t *testing.T) {
		t.Parallel()

		deps, taken := newDeps()

		var savedToken string
		deps.store.SaveFunc = func(
			_ context.Context,
			token string,
			_ domain.UserID,
			_ time.Duration,
		) error {
			savedToken = token
			return nil
		}

		res, err := deps.service().Refresh(t.Context(), userv1.RefreshRequest_builder{
			RefreshToken: "known-refresh-token",
		}.Build())

		require.NoError(t, err)
		assert.Equal(t, "new-access", res.GetAccessToken())
		assert.Equal(t, "new-refresh", res.GetRefreshToken())
		assert.Equal(t, []string{"known-refresh-token"}, *taken)
		assert.Equal(t, "new-refresh", savedToken)
	})

	t.Run("empty token is unauthenticated", func(t *testing.T) {
		t.Parallel()

		deps, taken := newDeps()

		_, err := deps.service().Refresh(t.Context(), userv1.RefreshRequest_builder{}.Build())

		message := requireStatus(t, err, codes.Unauthenticated)
		assert.Equal(t, usecase.ErrInvalidRefreshToken.Error(), message)
		assert.Empty(t, *taken)
	})

	t.Run("unknown token is unauthenticated", func(t *testing.T) {
		t.Parallel()

		deps, _ := newDeps()

		_, err := deps.service().Refresh(t.Context(), userv1.RefreshRequest_builder{
			RefreshToken: "stolen-token",
		}.Build())

		requireStatus(t, err, codes.Unauthenticated)
	})
}

func TestUserServiceLogout(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()

	newDeps := func() (*userDeps, *[]string) {
		deps := newUserDeps()

		var taken []string
		deps.store.TakeFunc = func(_ context.Context, token string) (domain.UserID, error) {
			if token != "known-refresh-token" {
				return domain.UserID{}, interfaces.ErrNotFound
			}

			taken = append(taken, token)

			return user, nil
		}

		return deps, &taken
	}

	t.Run("revokes the token", func(t *testing.T) {
		t.Parallel()

		deps, taken := newDeps()

		res, err := deps.service().Logout(t.Context(), userv1.LogoutRequest_builder{
			RefreshToken: "known-refresh-token",
		}.Build())

		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, []string{"known-refresh-token"}, *taken)
	})

	t.Run("empty token is invalid argument", func(t *testing.T) {
		t.Parallel()

		deps, taken := newDeps()

		_, err := deps.service().Logout(t.Context(), userv1.LogoutRequest_builder{}.Build())

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Equal(t, "missing refresh token", message)
		assert.Empty(t, *taken)
	})

	t.Run("unknown token is not an error", func(t *testing.T) {
		t.Parallel()

		deps, _ := newDeps()

		_, err := deps.service().Logout(t.Context(), userv1.LogoutRequest_builder{
			RefreshToken: "unknown-token",
		}.Build())

		assert.NoError(t, err)
	})

	t.Run("storage failures are masked", func(t *testing.T) {
		t.Parallel()

		deps, _ := newDeps()
		deps.store.TakeFunc = func(context.Context, string) (domain.UserID, error) {
			return domain.UserID{}, errors.New("redis is down")
		}

		_, err := deps.service().Logout(t.Context(), userv1.LogoutRequest_builder{
			RefreshToken: "known-refresh-token",
		}.Build())

		requireStatus(t, err, codes.Internal)
	})
}
