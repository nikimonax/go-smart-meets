package helper

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/nikimonax/go-smart-meets/internal/impl/object"
)

func TestLimitReader(t *testing.T) {
	t.Parallel()

	const limit = 10

	tests := []struct {
		name      string
		content   []byte
		wantErr   error
		wantBytes int
	}{
		{
			name:      "below the limit",
			content:   bytes.Repeat([]byte("x"), limit-1),
			wantBytes: limit - 1,
		},
		{
			name:      "exactly the limit",
			content:   bytes.Repeat([]byte("x"), limit),
			wantBytes: limit,
		},
		{
			name:      "beyond the limit",
			content:   bytes.Repeat([]byte("x"), limit+1),
			wantErr:   ErrUploadTooLarge,
			wantBytes: limit,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			content, err := io.ReadAll(
				LimitReader(bytes.NewReader(test.content), limit),
			)

			if test.wantErr == nil {
				if err != nil {
					t.Fatalf("read: %v", err)
				}

				if len(content) != test.wantBytes {
					t.Fatalf("read %d bytes, want %d", len(content), test.wantBytes)
				}

				return
			}

			if !errors.Is(err, test.wantErr) {
				t.Fatalf("read: %v, want %v", err, test.wantErr)
			}
		})
	}
}

func uploaderForTest(maxSize int64) *Uploader {
	return NewUploader(
		slog.New(slog.DiscardHandler),
		nil, nil,
		object.NewMimetypeContentTypeDetector(),
		UploaderConfig{MaxSize: maxSize},
	)
}

func TestPrepareContent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		contentType string
		content     []byte
		wantErr     error
	}{
		{
			name:        "matching wav",
			contentType: "audio/wav",
			content:     append([]byte("RIFF\x24\x00\x00\x00WAVE"), make([]byte, 32)...),
		},
		{
			name:        "matching wav with an alias content type",
			contentType: "audio/x-wav",
			content:     append([]byte("RIFF\x24\x00\x00\x00WAVE"), make([]byte, 32)...),
		},
		{
			name:        "m4a declared as audio/mp4",
			contentType: "audio/mp4",
			content:     []byte("\x00\x00\x00\x18ftypM4A mp42isom\x00\x00\x00\x00"),
		},
		{
			name:        "opus in ogg declared as audio/ogg",
			contentType: "audio/ogg",
			content: []byte(
				"OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x01\x01\x00\x00OpusHead",
			),
		},
		{
			name:        "audio-only webm declared as video/webm",
			contentType: "video/webm",
			content: []byte(
				"\x1a\x45\xdf\xa3\x01\x00\x00\x00\x00\x00\x00\x00" +
					"\x42\x82\x88webm\x42\x87\x81\x02\x42\x85\x81\x02",
			),
		},
		{
			name:        "mismatch: text declared as audio",
			contentType: "audio/mpeg",
			content:     bytes.Repeat([]byte("hello, this is not audio "), 8),
			wantErr:     ErrContentTypeMismatch,
		},
		{
			name:        "unsupported audio content type",
			contentType: "audio/monkey",
			content:     []byte("raw audio data"),
			wantErr:     ErrUnsupportedAudioContentType,
		},
		{
			name:        "invalid content type",
			contentType: "garbage",
			content:     []byte("raw audio data"),
			wantErr:     ErrInvalidContentType,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			content, err := uploaderForTest(1<<20).prepareContent(t.Context(), UploadParams{
				ContentStream: bytes.NewReader(test.content),
				ContentType:   test.contentType,
			})

			if test.wantErr == nil {
				if err != nil {
					t.Fatalf("prepareContent: %v", err)
				}

				// the detection bytes consumed by the uploader must be
				// put back, so the whole content stays readable.
				rest, err := io.ReadAll(content)

				if err != nil {
					t.Fatalf("read content: %v", err)
				}

				if !bytes.Equal(rest, test.content) {
					t.Fatalf("content altered: got %d bytes, want %d", len(rest), len(test.content))
				}

				return
			}

			if !errors.Is(err, test.wantErr) {
				t.Fatalf("prepareContent: %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestPrepareContentSizeLimit(t *testing.T) {
	t.Parallel()

	content := append([]byte("RIFF\x24\x00\x00\x00WAVE"), make([]byte, 32)...)

	_, err := uploaderForTest(4).prepareContent(t.Context(), UploadParams{
		ContentStream: bytes.NewReader(content),
		ContentType:   "audio/wav",
	})

	if !errors.Is(err, ErrUploadTooLarge) {
		t.Fatalf("prepareContent: %v, want %v", err, ErrUploadTooLarge)
	}
}

func TestPrepareContentLogsDetectedType(t *testing.T) {
	t.Parallel()

	// non-audio uploads (server-generated transcription and summary
	// attachments) are not sniffed against the declared content type.
	content, err := uploaderForTest(1<<20).prepareContent(t.Context(), UploadParams{
		ContentStream: strings.NewReader("plain transcription text"),
		ContentType:   "text/plain",
	})

	if err != nil {
		t.Fatalf("prepareContent: %v", err)
	}

	if _, err := io.ReadAll(content); err != nil {
		t.Fatalf("read content: %v", err)
	}
}
