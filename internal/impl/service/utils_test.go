package service

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	"github.com/nikimonax/go-smart-meets/internal/domain"
	meetingv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/meeting/v1"
)

func TestUserIDContext(t *testing.T) {
	t.Parallel()

	t.Run("roundtrip", func(t *testing.T) {
		t.Parallel()

		user := domain.NewUserID()

		id, err := UserIDFromContext(authCtx(user))

		require.NoError(t, err)
		assert.Equal(t, user, id)
	})

	t.Run("missing user is unauthenticated", func(t *testing.T) {
		t.Parallel()

		_, err := UserIDFromContext(t.Context())

		assert.ErrorIs(t, err, ErrUnauthenticated)
	})
}

func TestChecksumSHA256FromMetadata(t *testing.T) {
	t.Parallel()

	valid := strings.Repeat("ab", 32)

	t.Run("absent checksum", func(t *testing.T) {
		t.Parallel()

		checksum, err := checksumSHA256FromMetadata(meetingv1.FileMetadata_builder{}.Build())

		require.NoError(t, err)
		assert.Nil(t, checksum)
	})

	t.Run("checksum is lowercased", func(t *testing.T) {
		t.Parallel()

		upper := strings.ToUpper(valid)

		checksum, err := checksumSHA256FromMetadata(meetingv1.FileMetadata_builder{
			ChecksumSha256: &upper,
		}.Build())

		require.NoError(t, err)
		require.NotNil(t, checksum)
		assert.Equal(t, valid, *checksum)
	})

	t.Run("too short checksum is invalid argument", func(t *testing.T) {
		t.Parallel()

		short := "ab"

		_, err := checksumSHA256FromMetadata(meetingv1.FileMetadata_builder{
			ChecksumSha256: &short,
		}.Build())

		requireStatus(t, err, codes.InvalidArgument)
	})

	t.Run("non-hex checksum is invalid argument", func(t *testing.T) {
		t.Parallel()

		nonHex := strings.Repeat("g", 64)

		_, err := checksumSHA256FromMetadata(meetingv1.FileMetadata_builder{
			ChecksumSha256: &nonHex,
		}.Build())

		requireStatus(t, err, codes.InvalidArgument)
	})
}

func TestUploadStreamReader(t *testing.T) {
	t.Parallel()

	newStream := func(reqs ...*meetingv1.UploadAudioRequest) *uploadStreamReader {
		return &uploadStreamReader{stream: &fakeClientStream[
			meetingv1.UploadAudioRequest, meetingv1.UploadAudioResponse,
		]{ctx: t.Context(), reqs: reqs}}
	}

	chunk := func(data string) *meetingv1.UploadAudioRequest {
		return meetingv1.UploadAudioRequest_builder{Chunk: []byte(data)}.Build()
	}

	t.Run("spans chunk boundaries", func(t *testing.T) {
		t.Parallel()

		reader := newStream(chunk("hello"), chunk(" world"))

		content, err := io.ReadAll(reader)

		require.NoError(t, err)
		assert.Equal(t, "hello world", string(content))
	})

	t.Run("partial reads keep the buffered tail", func(t *testing.T) {
		t.Parallel()

		reader := newStream(chunk("hello"))

		buffer := make([]byte, 2)

		n, err := reader.Read(buffer)
		require.NoError(t, err)
		assert.Equal(t, 2, n)
		assert.Equal(t, "he", string(buffer[:n]))

		n, err = reader.Read(buffer)
		require.NoError(t, err)
		assert.Equal(t, 2, n)
		assert.Equal(t, "ll", string(buffer[:n]))

		n, err = reader.Read(buffer)
		require.NoError(t, err)
		assert.Equal(t, 1, n)
		assert.Equal(t, "o", string(buffer[:n]))
	})

	t.Run("unexpected non-chunk data is invalid argument", func(t *testing.T) {
		t.Parallel()

		reader := newStream(
			chunk("hello"),
			meetingv1.UploadAudioRequest_builder{
				Metadata: meetingv1.FileMetadata_builder{MimeType: "audio/mpeg"}.Build(),
			}.Build(),
		)

		n, err := reader.Read(make([]byte, 8))
		require.NoError(t, err)
		assert.Equal(t, 5, n)

		_, err = reader.Read(make([]byte, 8))

		requireStatus(t, err, codes.InvalidArgument)
	})

	t.Run("propagates the stream end", func(t *testing.T) {
		t.Parallel()

		_, err := newStream().Read(make([]byte, 8))

		assert.ErrorIs(t, err, io.EOF)
	})
}

func TestUploadStreamWriter(t *testing.T) {
	t.Parallel()

	stream := &fakeSendingStream[meetingv1.UploadAudioRequest, meetingv1.UploadAudioResponse]{}
	writer := &uploadStreamWriter{stream: stream}

	n, err := writer.Write([]byte("payload"))

	require.NoError(t, err)
	assert.Equal(t, len("payload"), n)
	require.Len(t, stream.sent, 1)
	assert.Equal(t, []byte("payload"), stream.sent[0].GetChunk())

	t.Run("send failures abort the write", func(t *testing.T) {
		t.Parallel()

		failing := &fakeSendingStream[meetingv1.UploadAudioRequest, meetingv1.UploadAudioResponse]{
			sendErr: io.ErrClosedPipe,
		}

		n, err := (&uploadStreamWriter{stream: failing}).Write([]byte("payload"))

		require.ErrorIs(t, err, io.ErrClosedPipe)
		assert.Zero(t, n)
	})
}
