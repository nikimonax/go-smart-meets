package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type FindMeetingAttachmentUseCase struct {
	logger *slog.Logger

	meetings interfaces.MeetingRepository
	objects  interfaces.ObjectStorage
	search   interfaces.SearchStrategy
}

func (usecase *FindMeetingAttachmentUseCase) Execute(
	ctx context.Context,
	data dto.FindMeetingAttachment,
) ([]dto.Match, error) {
	if data.Query == "" {
		return nil, ErrEmptyQuery
	}

	usecase.logger.InfoContext(ctx, "meeting attachment search requested",
		"user_id", data.UserID,
		"meeting_id", data.MeetingID,
		"kind", data.Kind,
		"query", data.Query,
	)

	switch data.Kind {
	case domain.AttachmentKindTranscription, domain.AttachmentKindSummary:
	default:
		return nil, fmt.Errorf("search is not supported for '%s' attachment", data.Kind)
	}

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

	defer func() { _ = downloadResult.Body.Close() }()

	return usecase.search.Find(ctx, downloadResult.Body, data.Query)
}

func NewFindMeetingAttachmentUseCase(
	logger *slog.Logger,
	meetings interfaces.MeetingRepository,
	objects interfaces.ObjectStorage,
	search interfaces.SearchStrategy,
) *FindMeetingAttachmentUseCase {
	return &FindMeetingAttachmentUseCase{
		logger:   logger,
		meetings: meetings,
		objects:  objects,
		search:   search,
	}
}
