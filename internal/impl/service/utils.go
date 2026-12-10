package service

import (
	"io"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	meetingv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/meeting/v1"
)

type uploadStreamReader struct {
	stream grpc.ClientStreamingServer[
		meetingv1.UploadAudioRequest,
		meetingv1.UploadAudioResponse,
	]
	buf []byte
}

// Read implements [io.Reader].
func (reader *uploadStreamReader) Read(p []byte) (int, error) {
	for len(reader.buf) == 0 {
		req, err := reader.stream.Recv()

		if err != nil {
			return 0, err
		}

		if !req.HasChunk() {
			return 0, status.Error(codes.InvalidArgument, "unexpected stream data")
		}

		reader.buf = req.GetChunk()
	}

	n := copy(p, reader.buf)
	reader.buf = reader.buf[n:]
	return n, nil
}

var _ io.Reader = (*uploadStreamReader)(nil)

type uploadStreamWriter struct {
	stream grpc.ClientStreamingClient[
		meetingv1.UploadAudioRequest,
		meetingv1.UploadAudioResponse,
	]
}

// Write implements [io.Writer].
func (writer *uploadStreamWriter) Write(p []byte) (n int, err error) {
	req := meetingv1.UploadAudioRequest_builder{Chunk: p}.Build()

	if err := writer.stream.Send(req); err != nil {
		return 0, err
	}

	return len(p), nil
}

var _ io.Writer = (*uploadStreamWriter)(nil)
