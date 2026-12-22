package auth_test

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/auth"
)

func newIssuer(secret string, accessTTL time.Duration) *auth.JWTTokenIssuer {
	return auth.NewJWTTokenIssuer(
		secret,
		accessTTL,
		30*24*time.Hour,
	)
}

func TestJWTTokenIssuerIssue(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	issuer := newIssuer("secret", time.Hour)

	pair, err := issuer.Issue(t.Context(), user)

	require.NoError(t, err)
	assert.NotEmpty(t, pair.AccessToken)
	assert.Len(t, pair.RefreshToken, 43) // 32 bytes base64 raw url

	// the access token carries the user as the subject and expires
	// after the configured TTL
	claims := &jwt.RegisteredClaims{}

	parsed, err := jwt.ParseWithClaims(
		pair.AccessToken,
		claims,
		func(_ *jwt.Token) (any, error) {
			return []byte("secret"), nil
		},
	)

	require.NoError(t, err)
	require.True(t, parsed.Valid)
	assert.Equal(t, user.String(), claims.Subject)
	assert.WithinDuration(
		t,
		time.Now().Add(time.Hour),
		claims.ExpiresAt.Time,
		time.Minute,
	)
}

func TestJWTTokenIssuerVerifyAccessToken(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	issuer := newIssuer("secret", time.Hour)

	pair, err := issuer.Issue(t.Context(), user)
	require.NoError(t, err)

	t.Run("round trip", func(t *testing.T) {
		t.Parallel()

		id, err := issuer.VerifyAccessToken(t.Context(), pair.AccessToken)

		require.NoError(t, err)
		assert.Equal(t, user, id)
	})

	t.Run("garbage token", func(t *testing.T) {
		t.Parallel()

		_, err := issuer.VerifyAccessToken(t.Context(), "garbage")

		require.ErrorIs(t, err, interfaces.ErrInvalidToken)
	})

	t.Run("signed with another secret", func(t *testing.T) {
		t.Parallel()

		other := newIssuer("another secret", time.Hour)

		foreign, err := other.Issue(t.Context(), user)
		require.NoError(t, err)

		_, err = issuer.VerifyAccessToken(t.Context(), foreign.AccessToken)

		require.ErrorIs(t, err, interfaces.ErrInvalidToken)
	})

	t.Run("expired token", func(t *testing.T) {
		t.Parallel()

		expired := newIssuer("secret", -time.Minute)

		pair, err := expired.Issue(t.Context(), user)
		require.NoError(t, err)

		_, err = issuer.VerifyAccessToken(t.Context(), pair.AccessToken)

		require.ErrorIs(t, err, interfaces.ErrExpiredToken)
	})

	t.Run("unexpected signing method", func(t *testing.T) {
		t.Parallel()

		unsigned, err := jwt.NewWithClaims(
			jwt.SigningMethodNone,
			jwt.RegisteredClaims{
				Subject:   user.String(),
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			},
		).SignedString(jwt.UnsafeAllowNoneSignatureType)

		require.NoError(t, err)

		_, err = issuer.VerifyAccessToken(t.Context(), unsigned)

		require.ErrorIs(t, err, interfaces.ErrInvalidToken)
	})

	t.Run("subject is not a user id", func(t *testing.T) {
		t.Parallel()

		token, err := jwt.NewWithClaims(
			jwt.SigningMethodHS256,
			jwt.RegisteredClaims{
				Subject:   "not-a-uuid",
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			},
		).SignedString([]byte("secret"))

		require.NoError(t, err)

		_, err = issuer.VerifyAccessToken(t.Context(), token)

		require.ErrorIs(t, err, interfaces.ErrInvalidToken)
	})
}

func TestJWTTokenIssuerRefreshTokenTTL(t *testing.T) {
	t.Parallel()

	issuer := auth.NewJWTTokenIssuer("secret", time.Hour, 7*24*time.Hour)

	assert.Equal(t, 7*24*time.Hour, issuer.RefreshTokenTTL())
}
