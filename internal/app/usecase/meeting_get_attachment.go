package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type GetMeetingAttachmentUseCase struct {
	logger *slog.Logger

	meetings interfaces.MeetingRepository
	objects  interfaces.ObjectStorage
}

func (usecase *GetMeetingAttachmentUseCase) Execute(
	ctx context.Context,
	data dto.GetMeetingAttachment,
) (*dto.GetMeetingAttachmentResult, error) {
	usecase.logger.InfoContext(ctx, "meeting attachment requested",
		"user_id", data.UserID,
		"meeting_id", data.MeetingID,
		"kind", data.Kind,
	)

	meeting, err := usecase.meetings.GetForUser(ctx, data.MeetingID, data.UserID)

	if err != nil {
		return nil, err
	}

	var metadata *domain.ObjectMetadata

	for kind, attachment := range meeting.Attachments.Iter() {
		if kind == data.Kind {
			metadata = &attachment
			break
		}
	}

	if metadata == nil {
		return nil, fmt.Errorf("%w: %s", ErrNoAttachment, data.Kind)
	}

	downloadResult, err := usecase.objects.Download(ctx, &dto.ObjectDownloadParams{
		Key: metadata.Key,
	})

	if err != nil {
		return nil, err
	}

	return &dto.GetMeetingAttachmentResult{
		Metadata:      *metadata,
		ContentStream: downloadResult.Body,
	}, nil
}

func NewGetMeetingAttachmentUseCase(
	logger *slog.Logger,
	meetings interfaces.MeetingRepository,
	objects interfaces.ObjectStorage,
) *GetMeetingAttachmentUseCase {
	return &GetMeetingAttachmentUseCase{
		logger:   logger,
		meetings: meetings,
		objects:  objects,
	}
}
