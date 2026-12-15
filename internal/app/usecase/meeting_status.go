package usecase

import (
	"context"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type GetMeetingStatusUseCase struct {
	meetings interfaces.MeetingRepository
}

func (usecase *GetMeetingStatusUseCase) Execute(
	ctx context.Context,
	data dto.GetMeetingStatus,
) (domain.MeetingStatus, error) {
	meeting, err := usecase.meetings.Get(ctx, data.MeetingID)

	if err != nil {
		return domain.MeetingStatus{}, err
	}

	return meeting.Status, nil
}

func NewGetMeetingStatusUseCase(
	meetings interfaces.MeetingRepository,
) *GetMeetingStatusUseCase {
	return &GetMeetingStatusUseCase{meetings: meetings}
}
