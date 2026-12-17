package service

import (
	"context"
	"errors"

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
