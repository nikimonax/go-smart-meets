package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

var ErrEmptyQuestion = errors.New("question is empty")

type ChatMeetingUseCase struct {
	logger *slog.Logger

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

	usecase.logger.InfoContext(ctx, "meeting chat started",
		"user_id", data.UserID,
		"meeting_id", data.MeetingID,
	)

	start := time.Now()

	if _, err := usecase.meetings.GetForUser(ctx, data.MeetingID, data.UserID); err != nil {
		return dto.ChatMeetingResult{}, err
	}

	answer, err := usecase.agent.Chat(ctx, data.UserID, data.MeetingID, data.Question)

	if err != nil {
		return dto.ChatMeetingResult{}, err
	}

	usecase.logger.InfoContext(ctx, "meeting chat finished",
		"user_id", data.UserID,
		"meeting_id", data.MeetingID,
		"duration", time.Since(start),
	)

	return dto.ChatMeetingResult{Answer: answer}, nil
}

func NewChatMeetingUseCase(
	logger *slog.Logger,
	meetings interfaces.MeetingRepository,
	agent interfaces.MeetingAgentClient,
) *ChatMeetingUseCase {
	return &ChatMeetingUseCase{
		logger:   logger,
		meetings: meetings,
		agent:    agent,
	}
}
