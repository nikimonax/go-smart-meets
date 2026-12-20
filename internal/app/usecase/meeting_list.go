package usecase

import (
	"context"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type ListMeetingsUseCase struct {
	logger *slog.Logger

	meetings interfaces.MeetingRepository
}

func (usecase *ListMeetingsUseCase) Execute(
	ctx context.Context,
	data dto.ListMeetings,
) ([]*domain.MeetingInfo, error) {
	infos, err := usecase.meetings.List(ctx, data.UserID)

	if err != nil {
		return nil, err
	}

	usecase.logger.DebugContext(ctx, "meetings listed",
		"user_id", data.UserID,
		"count", len(infos),
	)

	return infos, nil
}

func NewListMeetingsUseCase(
	logger *slog.Logger,
	meetings interfaces.MeetingRepository,
) *ListMeetingsUseCase {
	return &ListMeetingsUseCase{
		logger:   logger,
		meetings: meetings,
	}
}
