package usecase

import (
	"context"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type GetMeetingStatusUseCase struct {
	logger *slog.Logger

	meetings interfaces.MeetingRepository
}

func (usecase *GetMeetingStatusUseCase) Execute(
	ctx context.Context,
	data dto.GetMeetingStatus,
) (domain.MeetingStatus, error) {
	usecase.logger.DebugContext(ctx, "meeting status requested",
		"user_id", data.UserID,
		"meeting_id", data.MeetingID,
	)

	meeting, err := usecase.meetings.GetForUser(ctx, data.MeetingID, data.UserID)

	if err != nil {
		return domain.MeetingStatus{}, err
	}

	return meeting.Status, nil
}

func NewGetMeetingStatusUseCase(
	logger *slog.Logger,
	meetings interfaces.MeetingRepository,
) *GetMeetingStatusUseCase {
	return &GetMeetingStatusUseCase{
		logger:   logger,
		meetings: meetings,
	}
}
