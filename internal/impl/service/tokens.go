package service

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"strings"
	"time"

	"google.golang.org/grpc/credentials"
)

const authorizationHeader = "authorization"

// Tokens as issued by the server on login.
type Tokens struct {
	// Username of the user the tokens were issued for, kept for
	// future refresh & logout flows.
	Username     string `json:"username,omitempty"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// ErrNotLoggedIn is returned when no tokens are stored for the user.
var ErrNotLoggedIn = errors.New("not logged in")

// TokenProvider supplies the token pair stored by the client,
// e.g. in the OS keyring.
type TokenProvider interface {
	Load() (Tokens, error)
}

type tokenCredentials struct {
	provider   TokenProvider
	requireTLS bool
}

// NewTokenCredentials builds [credentials.PerRPCCredentials] that attach
// the stored access token to every request as `authorization: bearer`.
func NewTokenCredentials(
	provider TokenProvider,
	requireTLS bool,
) credentials.PerRPCCredentials {
	return &tokenCredentials{provider: provider, requireTLS: requireTLS}
}

// GetRequestMetadata implements [credentials.PerRPCCredentials].
func (creds *tokenCredentials) GetRequestMetadata(
	_ context.Context,
	_ ...string,
) (map[string]string, error) {
	tokens, err := creds.provider.Load()

	// Not logged in yet: send no header so that public methods
	// (register, login) still work.
	if errors.Is(err, ErrNotLoggedIn) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return map[string]string{
		authorizationHeader: "Bearer " + tokens.AccessToken,
	}, nil
}

// RequireTransportSecurity implements [credentials.PerRPCCredentials].
func (creds *tokenCredentials) RequireTransportSecurity() bool {
	return creds.requireTLS
}

var _ credentials.PerRPCCredentials = (*tokenCredentials)(nil)

// accessTokenExpiry extracts the `exp` claim of a JWT-formatted
// access token. It reports false when the token is not parseable,
// e.g. the server issues opaque tokens.
func accessTokenExpiry(accessToken string) (time.Time, bool) {
	parts := strings.Split(accessToken, ".")

	if len(parts) != 3 {
		return time.Time{}, false
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])

	if err != nil {
		return time.Time{}, false
	}

	var claims struct {
		Expiry int64 `json:"exp"`
	}

	if err := json.Unmarshal(payload, &claims); err != nil || claims.Expiry == 0 {
		return time.Time{}, false
	}

	return time.Unix(claims.Expiry, 0), true
}
