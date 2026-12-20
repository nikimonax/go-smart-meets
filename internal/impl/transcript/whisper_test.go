package transcript

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestServer(
	t *testing.T,
	handler http.HandlerFunc,
) (*httptest.Server, *WhisperClient) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	baseURL, err := url.Parse(server.URL)
	require.NoError(t, err)

	return server, NewWhisperClient(baseURL, server.Client())
}

func TestWhisperClientInferenceSuccess(t *testing.T) {
	t.Parallel()

	var (
		gotFormat   string
		gotFilename string
		gotContent  []byte
	)

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/inference", r.URL.Path)

		assert.NoError(t, r.ParseMultipartForm(1<<20))
		gotFormat = r.FormValue("response_format")

		file, header, err := r.FormFile("file")
		assert.NoError(t, err)

		defer func() { _ = file.Close() }()

		gotFilename = header.Filename

		gotContent, err = io.ReadAll(file)
		assert.NoError(t, err)

		_, _ = w.Write([]byte("transcript text"))
	})

	adapter := NewWhisperAdapter(client)

	result, err := adapter.Transcribe(t.Context(), strings.NewReader("audio bytes"))

	require.NoError(t, err)
	defer func() { _ = result.Close() }()

	transcription, err := io.ReadAll(result)

	require.NoError(t, err)
	assert.Equal(t, "transcript text", string(transcription))

	assert.Equal(t, "text", gotFormat)
	assert.Equal(t, "audio", gotFilename)
	assert.Equal(t, "audio bytes", string(gotContent))
}

func TestWhisperClientInferenceHTTPError(t *testing.T) {
	t.Parallel()

	_, client := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("whisper is overloaded"))
	})

	_, err := client.Inference(t.Context(), strings.NewReader("audio bytes"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "whisper is overloaded")
	assert.Contains(t, err.Error(), "503")
}

func TestWhisperClientInferenceTransportError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
	)
	server.Close()

	baseURL, err := url.Parse(server.URL)
	require.NoError(t, err)

	client := NewWhisperClient(baseURL, nil)

	_, err = client.Inference(t.Context(), strings.NewReader("audio bytes"))

	require.Error(t, err)
}

func TestStreamInferencePayloadCopyError(t *testing.T) {
	t.Parallel()

	pr, pw := io.Pipe()
	defer func() { _ = pr.Close() }()

	// io.Pipe is unbuffered: drain the read side so that the payload
	// writer can make progress
	go func() { _, _ = io.Copy(io.Discard, pr) }()

	mw := multipart.NewWriter(pw)

	errCh := make(chan error, 1)

	copyErr := errors.New("read failure")

	go streamInferencePayload(mw, pw, iotest.ErrReader(copyErr), errCh)

	err := <-errCh

	require.ErrorIs(t, err, copyErr)
}

func TestStreamInferencePayloadClosedPipe(t *testing.T) {
	t.Parallel()

	pr, pw := io.Pipe()
	defer func() { _ = pr.Close() }()

	go func() { _, _ = io.Copy(io.Discard, pr) }()

	mw := multipart.NewWriter(pw)

	errCh := make(chan error, 1)

	// an io.ErrClosedPipe failure is reported by closing the pipe
	// alone, without joining the errors
	go streamInferencePayload(mw, pw, iotest.ErrReader(io.ErrClosedPipe), errCh)

	assert.NoError(t, <-errCh)
}
