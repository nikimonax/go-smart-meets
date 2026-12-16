package usecase

import (
	"context"
	"fmt"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type GetMeetingAttachmentUseCase struct {
	meetings interfaces.MeetingRepository
	objects  interfaces.ObjectStorage
}

func (usecase *GetMeetingAttachmentUseCase) Execute(
	ctx context.Context,
	data dto.GetMeetingAttachment,
) (*dto.GetMeetingAttachmentResult, error) {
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

	return &dto.GetMeetingAttachmentResult{
		Metadata:      *metadata,
		ContentStream: downloadResult.Body,
	}, nil
}

func NewGetMeetingAttachmentUseCase(
	meetings interfaces.MeetingRepository,
	objects interfaces.ObjectStorage,
) *GetMeetingAttachmentUseCase {
	return &GetMeetingAttachmentUseCase{
		meetings: meetings,
		objects:  objects,
	}
}
