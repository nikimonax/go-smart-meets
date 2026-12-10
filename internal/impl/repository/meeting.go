package repository

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/database/generated"
)

type PgxMeetingRepository struct {
	queries *generated.Queries
}

// Add implements [interfaces.MeetingRepository].
func (repo *PgxMeetingRepository) Add(
	ctx context.Context,
	meeting *domain.Meeting,
) error {
	err := repo.queries.InsertMeeting(ctx, generated.InsertMeetingParams{
		ID:        meeting.ID,
		Name:      meeting.Name,
		Status:    meeting.Status,
		CreatedBy: meeting.CreatedBy,
	})

	if err != nil {
		return err
	}

	for kind, metadata := range meeting.Attachments.Iter() {
		params1 := generated.InsertObjectParams{
			ID: pgtype.UUID{
				Bytes: uuid.New(),
				Valid: true,
			},
			Key:           metadata.Key,
			ContentType:   metadata.ContentType,
			ContentSize:   metadata.Size,
			ContentSha256: metadata.SHA256,
		}
		if err := repo.queries.InsertObject(ctx, params1); err != nil {
			return err
		}

		params2 := generated.UpsertMeetingAttachmentParams{
			MeetingID: meeting.ID,
			Kind:      kind,
			ObjectKey: metadata.Key,
		}
		if err := repo.queries.UpsertMeetingAttachment(ctx, params2); err != nil {
			return err
		}
	}

	return nil
}

var _ interfaces.MeetingRepository = (*PgxMeetingRepository)(nil)

func NewPgxMeetingRepository(db generated.DBTX) *PgxMeetingRepository {
	return &PgxMeetingRepository{queries: generated.New(db)}
}
