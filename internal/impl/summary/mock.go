package summary

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

const MockFailures = 2

var MockSummary = domain.MeetingSummary{
	Title:   "Mock Meeting",
	Summary: "mock summary client: structured summary of the provided transcript",
	Topics:  []string{"mock topic one", "mock topic two"},
	Decisions: []domain.MeetingDecision{
		{
			Decision: "use the mock summary client",
			Context:  "no real LLM backend is configured",
		},
	},
}

type MockSummaryClient struct {
	summary  *domain.MeetingSummary
	failures int
}

func (mock *MockSummaryClient) Summary(
	_ context.Context,
	text io.Reader,
) (io.ReadCloser, error) {
	if mock.failures > 0 {
		mock.failures--

		return nil, errors.New("summary: mock summary client transient failure")
	}

	if _, err := io.Copy(io.Discard, text); err != nil {
		return nil, err
	}

	data, err := json.Marshal(mock.summary)

	if err != nil {
		return nil, err
	}

	return io.NopCloser(bytes.NewReader(data)), nil
}

var _ interfaces.SummaryClient = (*MockSummaryClient)(nil)

func NewMockSummaryClient(
	summary *domain.MeetingSummary,
	failures int,
) *MockSummaryClient {
	return &MockSummaryClient{summary: summary, failures: failures}
}
