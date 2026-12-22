package service

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubTokenProvider is a minimal TokenProvider stub: the in-package
// tests cannot use the generated mocks without an import cycle.
type stubTokenProvider struct {
	tokens Tokens
	err    error
}

func (provider *stubTokenProvider) Load() (Tokens, error) {
	return provider.tokens, provider.err
}

func TestTokenCredentialsGetRequestMetadata(t *testing.T) {
	t.Parallel()

	t.Run("attaches the bearer token", func(t *testing.T) {
		t.Parallel()

		creds := NewTokenCredentials(&stubTokenProvider{
			tokens: Tokens{AccessToken: "access-token"},
		}, true)

		metadata, err := creds.GetRequestMetadata(t.Context())

		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"authorization": "Bearer access-token",
		}, metadata)

		assert.True(t, creds.RequireTransportSecurity())
	})

	t.Run("not logged in sends no metadata", func(t *testing.T) {
		t.Parallel()

		creds := NewTokenCredentials(&stubTokenProvider{
			err: ErrNotLoggedIn,
		}, false)

		metadata, err := creds.GetRequestMetadata(t.Context())

		require.NoError(t, err)
		assert.Nil(t, metadata)

		assert.False(t, creds.RequireTransportSecurity())
	})

	t.Run("other failures are propagated", func(t *testing.T) {
		t.Parallel()

		loadErr := errors.New("keyring is locked")

		creds := NewTokenCredentials(&stubTokenProvider{err: loadErr}, true)

		_, err := creds.GetRequestMetadata(t.Context())

		require.ErrorIs(t, err, loadErr)
	})
}

func TestAccessTokenExpiry(t *testing.T) {
	t.Parallel()

	newToken := func(payload string) string {
		return "header." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".signature"
	}

	t.Run("parses the exp claim", func(t *testing.T) {
		t.Parallel()

		expiry, ok := accessTokenExpiry(newToken(`{"exp":1700000000}`))

		require.True(t, ok)
		assert.Equal(t, time.Unix(1700000000, 0), expiry)
	})

	t.Run("not a jwt", func(t *testing.T) {
		t.Parallel()

		_, ok := accessTokenExpiry("opaque-token")

		assert.False(t, ok)
	})

	t.Run("payload is not base64", func(t *testing.T) {
		t.Parallel()

		_, ok := accessTokenExpiry("header.@@@.signature")

		assert.False(t, ok)
	})

	t.Run("payload has no exp claim", func(t *testing.T) {
		t.Parallel()

		_, ok := accessTokenExpiry(newToken(`{"sub":"someone"}`))

		assert.False(t, ok)
	})

	t.Run("payload is not json", func(t *testing.T) {
		t.Parallel()

		_, ok := accessTokenExpiry(newToken("just a string"))

		assert.False(t, ok)
	})
}
