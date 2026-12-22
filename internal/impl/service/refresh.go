package service

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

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
	// expiryMargin is how long before an access token expires a
	// fresh one is requested when a stream opens.
	expiryMargin time.Duration

	// Serialises refresh attempts: the server deletes the used
	// refresh token, so only one exchange may be in flight.
	mu sync.Mutex
}

func NewRefreshInterceptor(
	store TokenStore,
	refresh RefreshFunc,
	expiryMargin time.Duration,
) *RefreshInterceptor {

	return &RefreshInterceptor{
		store:        store,
		refresh:      refresh,
		expiryMargin: expiryMargin,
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

// Stream implements the stream client interceptor. It refreshes the
// token pair proactively when the stored access token is nearly
// expired, and covers errors at stream creation. A stream rejected
// by the server (e.g. an expired access token) reports
// `Unauthenticated` only on the first Send/Recv, where Send surfaces
// it as `io.EOF`; such streams are transparently refreshed, reopened
// and the message retried once with the new access token.
func (interceptor *RefreshInterceptor) Stream() grpc.StreamClientInterceptor {
	return func(
		ctx context.Context,
		desc *grpc.StreamDesc,
		cc *grpc.ClientConn,
		method string,
		streamer grpc.Streamer,
		opts ...grpc.CallOption,
	) (grpc.ClientStream, error) {
		// The per-call metadata carrying the access token is attached
		// when the stream opens, and a stream rejected mid-flight
		// cannot always be replayed safely: refresh proactively
		// when the stored token is nearly expired.
		if interceptor.expiring() {
			if err := interceptor.refreshTokens(ctx, cc); err != nil {
				return nil, err
			}
		}

		stream, err := streamer(ctx, desc, cc, method, opts...)

		if err == nil {
			return &refreshClientStream{
				ClientStream: stream,
				interceptor:  interceptor,
				ctx:          ctx,
				desc:         desc,
				cc:           cc,
				method:       method,
				streamer:     streamer,
				opts:         opts,
			}, nil
		}

		if !interceptor.canRefresh(method, err) {
			return stream, err
		}

		if err := interceptor.refreshTokens(ctx, cc); err != nil {
			return nil, err
		}

		return streamer(ctx, desc, cc, method, opts...)
	}
}

// refreshClientStream wraps a [grpc.ClientStream] to transparently
// refresh the token pair and reopen the stream when the server
// rejects it with `Unauthenticated`, replaying the message once.
// A replay is safe only before any message has been sent or
// received, otherwise the server may have processed them already.
type refreshClientStream struct {
	grpc.ClientStream

	interceptor *RefreshInterceptor

	ctx      context.Context
	desc     *grpc.StreamDesc
	cc       *grpc.ClientConn
	method   string
	streamer grpc.Streamer
	opts     []grpc.CallOption

	sent     int
	received int
}

// SendMsg implements [grpc.ClientStream.SendMsg].
func (stream *refreshClientStream) SendMsg(m any) error {
	err := stream.ClientStream.SendMsg(m)

	if err == nil {
		stream.sent++
		return nil
	}

	// Only the first message may be replayed on a fresh stream.
	if stream.sent != 0 {
		return err
	}

	if !stream.interceptor.canRefresh(stream.method, stream.realStatus(err)) {
		return err
	}

	if err := stream.interceptor.refreshTokens(stream.ctx, stream.cc); err != nil {
		return err
	}

	if err := stream.reopen(); err != nil {
		return err
	}

	if err := stream.ClientStream.SendMsg(m); err != nil {
		return err
	}

	stream.sent++
	return nil
}

// RecvMsg implements [grpc.ClientStream.RecvMsg].
func (stream *refreshClientStream) RecvMsg(m any) error {
	err := stream.ClientStream.RecvMsg(m)

	if err == nil {
		stream.received++
		return nil
	}

	// Only the first message may be replayed on a fresh stream.
	if stream.received != 0 {
		return err
	}

	if !stream.interceptor.canRefresh(stream.method, err) {
		return err
	}

	if err := stream.interceptor.refreshTokens(stream.ctx, stream.cc); err != nil {
		return err
	}

	if err := stream.reopen(); err != nil {
		return err
	}

	return stream.ClientStream.RecvMsg(m)
}

// reopen swaps the wrapped stream for a fresh one opened with the
// tokens the interceptor has just saved: the per-call metadata
// carrying the access token is attached when the stream opens.
func (stream *refreshClientStream) reopen() error {
	fresh, err := stream.streamer(
		stream.ctx,
		stream.desc,
		stream.cc,
		stream.method,
		stream.opts...,
	)

	if err != nil {
		return err
	}

	stream.ClientStream = fresh
	return nil
}

// realStatus recovers the real RPC status after
// [grpc.ClientStream.SendMsg] has reported `io.EOF`, which
// gRPC defers to the receive side: the status is only
// available from a subsequent receive.
func (stream *refreshClientStream) realStatus(err error) error {
	if !errors.Is(err, io.EOF) {
		return err
	}

	var message any

	if recvErr := stream.ClientStream.RecvMsg(&message); recvErr != nil {
		return recvErr
	}

	return io.ErrUnexpectedEOF
}

// expiring reports whether the stored access token is expired or
// expires within the configured margin. Tokens that cannot be
// parsed (e.g. opaque ones) are never considered expiring: their
// rejection is still handled reactively.
func (interceptor *RefreshInterceptor) expiring() bool {
	tokens, err := interceptor.store.Load()

	if err != nil || tokens.AccessToken == "" {
		return false
	}

	expiry, ok := accessTokenExpiry(tokens.AccessToken)

	if !ok {
		return false
	}

	return time.Now().Add(interceptor.expiryMargin).After(expiry)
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
