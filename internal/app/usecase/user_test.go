package usecase

import (
	"errors"
	"testing"
	"time"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

func TestRegisterUserUseCase(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		users := newFakeUsers()
		usecase := NewRegisterUserUseCase(testLogger(), &fakePassword{}, users)

		result, err := usecase.Execute(t.Context(), dto.RegisterUser{
			Username: "alice",
			Password: "correct horse battery",
		})

		if err != nil {
			t.Fatalf("Execute: %v", err)
		}

		user, ok := users.byID[result.UserID]

		if !ok {
			t.Fatal("the user was not saved")
		}

		if user.PasswordHash != "hash:correct horse battery" {
			t.Errorf("password is stored in plain text: %q", user.PasswordHash)
		}
	})

	t.Run("weak password", func(t *testing.T) {
		t.Parallel()

		users := newFakeUsers()
		usecase := NewRegisterUserUseCase(testLogger(), &fakePassword{}, users)

		_, err := usecase.Execute(t.Context(), dto.RegisterUser{
			Username: "alice",
			Password: "weak",
		})

		if !errors.Is(err, ErrWeakPassword) {
			t.Fatalf("Execute: %v, want %v", err, ErrWeakPassword)
		}

		if len(users.byID) != 0 {
			t.Error("the user was saved despite the weak password")
		}
	})

	t.Run("duplicate username", func(t *testing.T) {
		t.Parallel()

		users := newFakeUsers()
		usecase := NewRegisterUserUseCase(testLogger(), &fakePassword{}, users)

		data := dto.RegisterUser{Username: "alice", Password: "correct horse battery"}

		if _, err := usecase.Execute(t.Context(), data); err != nil {
			t.Fatalf("first Execute: %v", err)
		}

		_, err := usecase.Execute(t.Context(), data)

		if !errors.Is(err, interfaces.ErrAlreadyExists) {
			t.Fatalf("second Execute: %v, want %v", err, interfaces.ErrAlreadyExists)
		}
	})

	t.Run("hash error", func(t *testing.T) {
		t.Parallel()

		hashErr := errors.New("argon2 failed")
		usecase := NewRegisterUserUseCase(
			testLogger(),
			&fakePassword{hashErr: hashErr},
			newFakeUsers(),
		)

		_, err := usecase.Execute(t.Context(), dto.RegisterUser{
			Username: "alice",
			Password: "correct horse battery",
		})

		if !errors.Is(err, hashErr) {
			t.Fatalf("Execute: %v, want %v", err, hashErr)
		}
	})
}

func usersWithAlice(t *testing.T) (*fakeUsers, *domain.User) {
	t.Helper()

	users := newFakeUsers()

	user := domain.NewUser("alice", "hash:secret")

	if err := users.Add(t.Context(), user); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	return users, user
}

func TestLoginUserUseCase(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		users, user := usersWithAlice(t)
		tokens := newFakeTokens()
		refresh := newFakeRefreshStore()

		usecase := NewLoginUserUseCase(testLogger(), &fakePassword{}, users, tokens, refresh)

		result, err := usecase.Execute(t.Context(), dto.LoginUser{
			Username: "alice",
			Password: "secret",
		})

		if err != nil {
			t.Fatalf("Execute: %v", err)
		}

		if result.AccessToken == "" || result.RefreshToken == "" {
			t.Fatalf("empty token pair: %+v", result)
		}

		// the refresh token must be stored with the issuer TTL
		storedUser, ok := refresh.tokens[result.RefreshToken]

		if !ok {
			t.Fatal("the refresh token was not saved")
		}

		if storedUser != user.ID {
			t.Errorf("refresh token user = %v, want %v", storedUser, user.ID)
		}

		if refresh.lastTTL != tokens.ttl {
			t.Errorf("refresh token ttl = %v, want %v", refresh.lastTTL, tokens.ttl)
		}
	})

	t.Run("unknown user does not reveal the reason", func(t *testing.T) {
		t.Parallel()

		usecase := NewLoginUserUseCase(
			testLogger(),
			&fakePassword{},
			newFakeUsers(),
			newFakeTokens(),
			newFakeRefreshStore(),
		)

		_, err := usecase.Execute(t.Context(), dto.LoginUser{
			Username: "ghost",
			Password: "whatever",
		})

		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("Execute: %v, want %v", err, ErrInvalidCredentials)
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		t.Parallel()

		users, _ := usersWithAlice(t)
		refresh := newFakeRefreshStore()

		usecase := NewLoginUserUseCase(
			testLogger(),
			&fakePassword{},
			users,
			newFakeTokens(),
			refresh,
		)

		_, err := usecase.Execute(t.Context(), dto.LoginUser{
			Username: "alice",
			Password: "not-the-secret",
		})

		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("Execute: %v, want %v", err, ErrInvalidCredentials)
		}

		if len(refresh.tokens) != 0 {
			t.Error("a refresh token was saved despite the failed login")
		}
	})

	t.Run("refresh store failure fails the login", func(t *testing.T) {
		t.Parallel()

		users, _ := usersWithAlice(t)

		refresh := newFakeRefreshStore()
		refresh.err = errors.New("redis is down")

		usecase := NewLoginUserUseCase(
			testLogger(),
			&fakePassword{},
			users,
			newFakeTokens(),
			refresh,
		)

		_, err := usecase.Execute(t.Context(), dto.LoginUser{
			Username: "alice",
			Password: "secret",
		})

		if err == nil {
			t.Fatal("Execute: no error, want one")
		}
	})
}

func TestRefreshUserUseCase(t *testing.T) {
	t.Parallel()

	newUsecase := func(t *testing.T) (*RefreshUserUseCase, *fakeTokens, *fakeRefreshStore) {
		t.Helper()

		tokens := newFakeTokens()
		refresh := newFakeRefreshStore()

		return NewRefreshUserUseCase(testLogger(), tokens, refresh), tokens, refresh
	}

	t.Run("empty token", func(t *testing.T) {
		t.Parallel()

		usecase, _, _ := newUsecase(t)

		_, err := usecase.Execute(t.Context(), "")

		if !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("Execute: %v, want %v", err, ErrInvalidRefreshToken)
		}
	})

	t.Run("unknown token", func(t *testing.T) {
		t.Parallel()

		usecase, _, _ := newUsecase(t)

		_, err := usecase.Execute(t.Context(), "unknown")

		if !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("Execute: %v, want %v", err, ErrInvalidRefreshToken)
		}
	})

	t.Run("rotation issues a new pair", func(t *testing.T) {
		t.Parallel()

		user := domain.NewUserID()

		tokens := newFakeTokens()
		refresh := newFakeRefreshStore()

		if err := refresh.Save(t.Context(), "old", user, time.Hour); err != nil {
			t.Fatalf("seed token: %v", err)
		}

		usecase := NewRefreshUserUseCase(testLogger(), tokens, refresh)

		result, err := usecase.Execute(t.Context(), "old")

		if err != nil {
			t.Fatalf("Execute: %v", err)
		}

		if result.RefreshToken == "old" {
			t.Error("the refresh token was not rotated")
		}

		// the old token must be consumed, the new one must be stored
		if _, err := refresh.Get(t.Context(), "old"); !errors.Is(err, interfaces.ErrNotFound) {
			t.Errorf("old token still valid: %v", err)
		}

		if _, err := refresh.Get(t.Context(), result.RefreshToken); err != nil {
			t.Errorf("new token is not stored: %v", err)
		}
	})

	t.Run("a token can be used only once", func(t *testing.T) {
		t.Parallel()

		user := domain.NewUserID()

		refresh := newFakeRefreshStore()

		if err := refresh.Save(t.Context(), "old", user, time.Hour); err != nil {
			t.Fatalf("seed token: %v", err)
		}

		usecase := NewRefreshUserUseCase(testLogger(), newFakeTokens(), refresh)

		if _, err := usecase.Execute(t.Context(), "old"); err != nil {
			t.Fatalf("first Execute: %v", err)
		}

		_, err := usecase.Execute(t.Context(), "old")

		if !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("second Execute: %v, want %v", err, ErrInvalidRefreshToken)
		}
	})

	t.Run("issue failure consumes the token anyway", func(t *testing.T) {
		t.Parallel()

		user := domain.NewUserID()

		issueErr := errors.New("signing key is missing")

		tokens := newFakeTokens()
		tokens.issueErr = issueErr

		refresh := newFakeRefreshStore()

		if err := refresh.Save(t.Context(), "old", user, time.Hour); err != nil {
			t.Fatalf("seed token: %v", err)
		}

		usecase := NewRefreshUserUseCase(testLogger(), tokens, refresh)

		_, err := usecase.Execute(t.Context(), "old")

		if !errors.Is(err, issueErr) {
			t.Fatalf("Execute: %v, want %v", err, issueErr)
		}

		// KNOWN SHARP EDGE: Take already consumed the token, so a
		// failed Issue/Save forces the user to log in again.
		if _, getErr := refresh.Get(
			t.Context(),
			"old",
		); !errors.Is(
			getErr,
			interfaces.ErrNotFound,
		) {
			t.Errorf("expected the old token to be consumed, got %v", getErr)
		}
	})
}

func TestLogoutUserUseCase(t *testing.T) {
	t.Parallel()

	t.Run("empty token", func(t *testing.T) {
		t.Parallel()

		usecase := NewLogoutUserUseCase(testLogger(), newFakeRefreshStore())

		if err := usecase.Execute(t.Context(), ""); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("Execute: %v, want %v", err, ErrInvalidRefreshToken)
		}
	})

	t.Run("unknown token is not an error", func(t *testing.T) {
		t.Parallel()

		usecase := NewLogoutUserUseCase(testLogger(), newFakeRefreshStore())

		if err := usecase.Execute(t.Context(), "unknown"); err != nil {
			t.Fatalf("Execute: %v", err)
		}
	})

	t.Run("success revokes the token", func(t *testing.T) {
		t.Parallel()

		user := domain.NewUserID()

		refresh := newFakeRefreshStore()

		if err := refresh.Save(t.Context(), "old", user, time.Hour); err != nil {
			t.Fatalf("seed token: %v", err)
		}

		usecase := NewLogoutUserUseCase(testLogger(), refresh)

		if err := usecase.Execute(t.Context(), "old"); err != nil {
			t.Fatalf("Execute: %v", err)
		}

		if _, err := refresh.Get(t.Context(), "old"); !errors.Is(err, interfaces.ErrNotFound) {
			t.Errorf("token still valid after logout: %v", err)
		}
	})
}
