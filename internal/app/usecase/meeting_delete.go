package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type DeleteMeetingUseCase struct {
	logger *slog.Logger

	uow     interfaces.UnitOfWork
	objects interfaces.ObjectStorage
}

func (usecase *DeleteMeetingUseCase) Execute(
	ctx context.Context,
	data dto.DeleteMeeting,
) error {
	usecase.logger.DebugContext(ctx, "meeting deletion requested",
		"user_id", data.UserID,
		"meeting_id", data.MeetingID,
	)

	var keys []domain.ObjectKey

	err := usecase.uow.RunInTx(ctx, func(tr interfaces.Transactional) error {
		meeting, err := tr.Meetings.GetForUser(ctx, data.MeetingID, data.UserID)

		if err != nil {
			return err
		}

		if err := meeting.CanBeDeleted(); err != nil {
			return err
		}

		for _, metadata := range meeting.Attachments.Iter() {
			keys = append(keys, metadata.Key)
		}

		return tr.Meetings.Delete(ctx, meeting.ID)
	})

	if err != nil {
		return err
	}

	for _, key := range keys {
		if err := usecase.objects.Delete(ctx, key); err != nil &&
			!errors.Is(err, interfaces.ErrNotFound) {
			usecase.logger.WarnContext(ctx, "failed to delete meeting object",
				"meeting_id", data.MeetingID,
				"object_key", key,
				"error", err,
			)
		}
	}

	usecase.logger.InfoContext(ctx, "meeting deleted",
		"user_id", data.UserID,
		"meeting_id", data.MeetingID,
	)

	return nil
}

func NewDeleteMeetingUseCase(
	logger *slog.Logger,
	uow interfaces.UnitOfWork,
	objects interfaces.ObjectStorage,
) *DeleteMeetingUseCase {
	return &DeleteMeetingUseCase{
		logger:  logger,
		uow:     uow,
		objects: objects,
	}
}
