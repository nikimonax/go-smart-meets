package usecase

import (
	"context"
	"fmt"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type FindMeetingAttachmentUseCase struct {
	meetings interfaces.MeetingRepository
	objects  interfaces.ObjectStorage
	search   interfaces.SearchStrategy
}

func (usecase *FindMeetingAttachmentUseCase) Execute(
	ctx context.Context,
	data dto.FindMeetingAttachment,
) ([]dto.Match, error) {
	if data.Query == "" {
		return nil, fmt.Errorf("query is empty")
	}

	switch data.Kind {
	case domain.AttachmentKindTranscription, domain.AttachmentKindSummary:
	default:
		return nil, fmt.Errorf("search is not supported for '%s' attachment", data.Kind)
	}

	meeting, err := usecase.meetings.Get(ctx, data.MeetingID)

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
		return nil, fmt.Errorf("meeting has no %s attachment", data.Kind)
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
	meetings interfaces.MeetingRepository,
	objects interfaces.ObjectStorage,
	search interfaces.SearchStrategy,
) *FindMeetingAttachmentUseCase {
	return &FindMeetingAttachmentUseCase{
		meetings: meetings,
		objects:  objects,
		search:   search,
	}
}
