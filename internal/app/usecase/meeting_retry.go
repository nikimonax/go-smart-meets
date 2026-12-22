package usecase

import (
	"context"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

type RetryMeetingUseCase struct {
	logger *slog.Logger

	uow interfaces.UnitOfWork
}

func (usecase *RetryMeetingUseCase) Execute(
	ctx context.Context,
	data dto.RetryMeeting,
) error {
	usecase.logger.DebugContext(ctx, "meeting processing retry requested",
		"user_id", data.UserID,
		"meeting_id", data.MeetingID,
	)

	return usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		meeting, err := tr.Meetings.GetForUser(ctx, data.MeetingID, data.UserID)

		if err != nil {
			return err
		}

		if err := meeting.RetryProcess(); err != nil {
			return err
		}

		if err := tr.Meetings.Save(ctx, meeting); err != nil {
			return err
		}

		// re-submit the meeting process job for a fresh run of all retries
		return tr.Background.SubmitMeetingProcess(ctx, meeting.ID)
	})
}

func NewRetryMeetingUseCase(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
) *RetryMeetingUseCase {
	return &RetryMeetingUseCase{
		logger: logger,
		uow:    uow,
	}
}
