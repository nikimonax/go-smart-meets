package service

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nikimonax/go-smart-meets/internal/domain"
)

func init() {
	// the service logs unmapped errors before masking them: keep the
	// tests output clean
	slog.SetDefault(slog.New(slog.DiscardHandler))
}

func testLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func authCtx(userID domain.UserID) context.Context {
	return WithUserID(context.Background(), userID)
}

// requireStatus asserts the gRPC status of err and returns its message.
func requireStatus(t *testing.T, err error, code codes.Code) string {
	t.Helper()

	require.Error(t, err)
	require.Equal(t, code, status.Code(err))

	return status.Convert(err).Message()
}

// fakeClientStream is a [grpc.ClientStreamingServer] that replays the
// queued requests and records the response passed to SendAndClose.
// Once the queue is drained, Recv returns recvErr or io.EOF.
type fakeClientStream[Req, Res any] struct {
	grpc.ServerStream

	ctx     context.Context
	reqs    []*Req
	recvErr error
	index   int

	responses []*Res
}

func (stream *fakeClientStream[Req, Res]) Context() context.Context {
	return stream.ctx
}

func (stream *fakeClientStream[Req, Res]) Recv() (*Req, error) {
	if stream.index >= len(stream.reqs) {
		if stream.recvErr != nil {
			return nil, stream.recvErr
		}

		return nil, io.EOF
	}

	req := stream.reqs[stream.index]
	stream.index++

	return req, nil
}

func (stream *fakeClientStream[Req, Res]) SendAndClose(res *Res) error {
	stream.responses = append(stream.responses, res)
	return nil
}

// fakeServerStream is a [grpc.ServerStreamingServer] that records the
// sent responses.
type fakeServerStream[Res any] struct {
	grpc.ServerStream

	ctx     context.Context
	sendErr error

	sent []*Res
}

func (stream *fakeServerStream[Res]) Context() context.Context {
	return stream.ctx
}

func (stream *fakeServerStream[Res]) Send(res *Res) error {
	if stream.sendErr != nil {
		return stream.sendErr
	}

	stream.sent = append(stream.sent, res)
	return nil
}

// fakeSendingStream is a [grpc.ClientStreamingClient] that records the
// sent requests.
type fakeSendingStream[Req, Res any] struct {
	grpc.ClientStream

	sendErr error

	sent []*Req
}

func (stream *fakeSendingStream[Req, Res]) Send(req *Req) error {
	if stream.sendErr != nil {
		return stream.sendErr
	}

	stream.sent = append(stream.sent, req)
	return nil
}

func (stream *fakeSendingStream[Req, Res]) CloseAndRecv() (*Res, error) {
	return nil, io.EOF
}
