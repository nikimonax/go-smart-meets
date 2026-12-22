package agent

import (
	"context"
	"errors"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

const (
	MockResponse = "mock meeting agent: answer about the meeting based on its data"
	MockFailures = 2
)

type MockMeetingAgentClient struct {
	response string
	failures int
}

func (mock *MockMeetingAgentClient) Chat(
	_ context.Context,
	_ domain.UserID,
	_ domain.MeetingID,
	question string,
) (string, error) {
	if mock.failures > 0 {
		mock.failures--

		return "", errors.New("chat: mock meeting agent transient failure")
	}

	return mock.response + "\n\nQuestion: " + question, nil
}

var _ interfaces.MeetingAgentClient = (*MockMeetingAgentClient)(nil)

func NewMockMeetingAgentClient(response string, failures int) *MockMeetingAgentClient {
	return &MockMeetingAgentClient{response: response, failures: failures}
}
