package usecase

import (
	"context"
	"errors"
	"strings"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

var ErrEmptyQuestion = errors.New("question is empty")

type ChatMeetingUseCase struct {
	meetings interfaces.MeetingRepository
	agent    interfaces.MeetingAgentClient
}

func (usecase *ChatMeetingUseCase) Execute(
	ctx context.Context,
	data dto.ChatMeeting,
) (dto.ChatMeetingResult, error) {
	if strings.TrimSpace(data.Question) == "" {
		return dto.ChatMeetingResult{}, ErrEmptyQuestion
	}

	if _, err := usecase.meetings.Get(ctx, data.MeetingID); err != nil {
		return dto.ChatMeetingResult{}, err
	}

	answer, err := usecase.agent.Chat(ctx, data.MeetingID, data.Question)

	if err != nil {
		return dto.ChatMeetingResult{}, err
	}

	return dto.ChatMeetingResult{Answer: answer}, nil
}

func NewChatMeetingUseCase(
	meetings interfaces.MeetingRepository,
	agent interfaces.MeetingAgentClient,
) *ChatMeetingUseCase {
	return &ChatMeetingUseCase{
		meetings: meetings,
		agent:    agent,
	}
}
