package usecase

import (
	"context"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type ListMeetingsUseCase struct {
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

	return infos, nil
}

func NewListMeetingsUseCase(
	meetings interfaces.MeetingRepository,
) *ListMeetingsUseCase {
	return &ListMeetingsUseCase{meetings: meetings}
}
