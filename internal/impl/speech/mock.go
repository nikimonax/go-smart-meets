package speech

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

const (
	MockResponse = "mock speech client: transcription of the provided audio"
	MockFailures = 2
)

type MockSpeechClient struct {
	response string
	failures int
}

func (mock *MockSpeechClient) Transcribe(
	_ context.Context,
	audio io.Reader,
) (io.ReadCloser, error) {
	if mock.failures > 0 {
		mock.failures--

		return nil, errors.New("transcript: mock speech client transient failure")
	}

	if _, err := io.Copy(io.Discard, audio); err != nil {
		return nil, err
	}

	return io.NopCloser(strings.NewReader(mock.response)), nil
}

var _ interfaces.SpeechClient = (*MockSpeechClient)(nil)

func NewMockSpeechClient(response string, failures int) *MockSpeechClient {
	return &MockSpeechClient{response: response, failures: failures}
}
