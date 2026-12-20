package service

import (
	"context"
	"strings"
	"testing"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	userv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/user/v1"
	"github.com/nikimonax/go-smart-meets/internal/testing/mock"
)

func TestAuthInterceptor(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()

	newIssuer := func(verifyErr error) *mock.MoqTokenIssuer {
		return &mock.MoqTokenIssuer{
			VerifyAccessTokenFunc: func(_ context.Context, token string) (domain.UserID, error) {
				if verifyErr != nil {
					return domain.UserID{}, verifyErr
				}

				assert.Equal(t, "valid-token", token)

				return user, nil
			},
		}
	}

	t.Run("injects the user id into the context", func(t *testing.T) {
		t.Parallel()

		interceptor := AuthInterceptor(newIssuer(nil))

		ctx, err := interceptor(metadata.NewIncomingContext(
			t.Context(),
			metadata.Pairs("authorization", "Bearer valid-token"),
		))

		require.NoError(t, err)

		id, err := UserIDFromContext(ctx)

		require.NoError(t, err)
		assert.Equal(t, user, id)
	})

	t.Run("missing header is unauthenticated", func(t *testing.T) {
		t.Parallel()

		ctx := metadata.NewIncomingContext(
			t.Context(),
			metadata.Pairs("authorization", "bearer valid-token"),
		)

		_, err := AuthInterceptor(newIssuer(nil))(ctx)
		require.NoError(t, err)

		_, err = AuthInterceptor(newIssuer(nil))(t.Context())

		requireStatus(t, err, codes.Unauthenticated)
	})

	t.Run("expired token is unauthenticated", func(t *testing.T) {
		t.Parallel()

		ctx := metadata.NewIncomingContext(
			t.Context(),
			metadata.Pairs("authorization", "bearer valid-token"),
		)

		_, err := AuthInterceptor(newIssuer(interfaces.ErrExpiredToken))(ctx)

		message := requireStatus(t, err, codes.Unauthenticated)
		assert.Equal(t, "access token expired", message)
	})

	t.Run("invalid token is unauthenticated", func(t *testing.T) {
		t.Parallel()

		ctx := metadata.NewIncomingContext(
			t.Context(),
			metadata.Pairs("authorization", "bearer valid-token"),
		)

		_, err := AuthInterceptor(newIssuer(interfaces.ErrInvalidToken))(ctx)

		message := requireStatus(t, err, codes.Unauthenticated)
		assert.Equal(t, "invalid access token", message)
	})
}

func TestMatchNotPublic(t *testing.T) {
	t.Parallel()

	callMeta := func(fullMethod string) interceptors.CallMeta {
		return interceptors.CallMeta{
			Service: fullMethod[1 : strings.Index(fullMethod[1:], "/")+1],
			Method:  fullMethod[strings.LastIndex(fullMethod, "/")+1:],
		}
	}

	public := []string{
		userv1.UserService_Register_FullMethodName,
		userv1.UserService_Login_FullMethodName,
		userv1.UserService_Refresh_FullMethodName,
		userv1.UserService_Logout_FullMethodName,
	}

	for _, method := range public {
		assert.False(t, MatchNotPublic(t.Context(), callMeta(method)), method)
	}

	protected := []string{
		"/meeting.v1.MeetingService/UploadAudio",
		"/meeting.v1.MeetingService/Chat",
		"/unknown.v1.Service/Method",
	}

	for _, method := range protected {
		assert.True(t, MatchNotPublic(t.Context(), callMeta(method)), method)
	}
}
