package service

import (
	"context"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
)

// TokenStore both reads and persists the token pair,
// e.g. in the OS keyring.
type TokenStore interface {
	TokenProvider
	Save(username string, accessToken, refreshToken string) error
}

// RefreshFunc exchanges a refresh token for a fresh token pair.
// It receives the connection the failed call travelled through,
// so the exchange may reuse it.
type RefreshFunc func(
	ctx context.Context,
	cc grpc.ClientConnInterface,
	refreshToken string,
) (dto.TokenPair, error)

// RefreshInterceptor transparently refreshes the token pair when
// a call fails with `Unauthenticated` and retries it once with
// the new access token.
type RefreshInterceptor struct {
	store   TokenStore
	refresh RefreshFunc

	// Serialises refresh attempts: the server deletes the used
	// refresh token, so only one exchange may be in flight.
	mu sync.Mutex
}

func NewRefreshInterceptor(
	store TokenStore,
	refresh RefreshFunc,
) *RefreshInterceptor {

	return &RefreshInterceptor{
		store:   store,
		refresh: refresh,
	}
}

// Unary implements the unary client interceptor.
func (interceptor *RefreshInterceptor) Unary() grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context,
		method string,
		req, reply any,
		cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker,
		opts ...grpc.CallOption,
	) error {
		err := invoker(ctx, method, req, reply, cc, opts...)

		if !interceptor.canRefresh(method, err) {
			return err
		}

		if err := interceptor.refreshTokens(ctx, cc); err != nil {
			return err
		}

		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

// Stream implements the stream client interceptor. Only errors at
// stream creation are retried: the per-call metadata carrying the
// access token is attached when the stream opens.
func (interceptor *RefreshInterceptor) Stream() grpc.StreamClientInterceptor {
	return func(
		ctx context.Context,
		desc *grpc.StreamDesc,
		cc *grpc.ClientConn,
		method string,
		streamer grpc.Streamer,
		opts ...grpc.CallOption,
	) (grpc.ClientStream, error) {
		stream, err := streamer(ctx, desc, cc, method, opts...)

		if !interceptor.canRefresh(method, err) {
			return stream, err
		}

		if err := interceptor.refreshTokens(ctx, cc); err != nil {
			return nil, err
		}

		return streamer(ctx, desc, cc, method, opts...)
	}
}

// canRefresh reports whether a failed call may be retried after
// refreshing: only protected methods fail with `Unauthenticated`
// when the access token is expired or invalid. Public methods
// (register, login, refresh, logout) must not trigger a refresh.
func (interceptor *RefreshInterceptor) canRefresh(
	method string,
	err error,
) bool {
	if err == nil {
		return false
	}

	if _, ok := publicMethods[method]; ok {
		return false
	}

	return status.Code(err) == codes.Unauthenticated
}

func (interceptor *RefreshInterceptor) refreshTokens(
	ctx context.Context,
	cc grpc.ClientConnInterface,
) error {
	// Blocked callers re-read the store below, so they pick up
	// the tokens a sibling goroutine has just saved instead of
	// replaying an already rotated refresh token.
	interceptor.mu.Lock()
	defer interceptor.mu.Unlock()

	tokens, err := interceptor.store.Load()

	if err != nil {
		return err
	}

	if tokens.RefreshToken == "" {
		return ErrNotLoggedIn
	}

	pair, err := interceptor.refresh(ctx, cc, tokens.RefreshToken)

	if err != nil {
		return err
	}

	return interceptor.store.Save(
		tokens.Username,
		pair.AccessToken,
		pair.RefreshToken,
	)
}
