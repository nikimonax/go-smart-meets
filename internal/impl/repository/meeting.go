package repository

import (
	"context"
	"log/slog"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/database/generated"
)

type PgxMeetingRepository struct {
	logger  *slog.Logger
	queries *generated.Queries
}

// Add implements [interfaces.MeetingRepository].
func (repo *PgxMeetingRepository) Add(
	ctx context.Context,
	meeting *domain.Meeting,
) error {
	err := repo.queries.InsertMeeting(ctx, generated.InsertMeetingParams{
		ID:               meeting.ID,
		Name:             meeting.Name,
		ProcessState:     meeting.Status.State,
		ProcessStep:      meeting.Status.Step,
		ProcessAttempt:   meeting.Status.Attempt,
		ProcessLastError: meeting.Status.LastError,
		CreatedBy:        meeting.CreatedBy,
	})

	if err != nil {
		return mapError(err)
	}

	return repo.upsertAttachments(ctx, meeting.ID, &meeting.Attachments)
}

// Get implements [interfaces.MeetingRepository].
func (repo *PgxMeetingRepository) Get(
	ctx context.Context,
	id domain.MeetingID,
) (*domain.Meeting, error) {
	data, err := repo.queries.SelectMeeting(ctx, id)

	if err != nil {
		return nil, mapError(err)
	}

	return repo.meetingWithAttachments(ctx, &data)
}

// GetForUser implements [interfaces.MeetingRepository].
func (repo *PgxMeetingRepository) GetForUser(
	ctx context.Context,
	id domain.MeetingID,
	userID domain.UserID,
) (*domain.Meeting, error) {
	data, err := repo.queries.SelectUserMeeting(ctx, generated.SelectUserMeetingParams{
		ID:        id,
		CreatedBy: userID,
	})

	if err != nil {
		return nil, mapError(err)
	}

	return repo.meetingWithAttachments(ctx, &data)
}

func (repo *PgxMeetingRepository) meetingWithAttachments(
	ctx context.Context,
	data *generated.Meeting,
) (*domain.Meeting, error) {
	meeting := domain.Meeting{
		ID:        data.ID,
		Name:      data.Name,
		CreatedBy: data.CreatedBy,
		CreatedAt: data.CreatedAt.Time,
		Status: domain.MeetingStatus{
			State:     data.ProcessState,
			Step:      data.ProcessStep,
			Attempt:   data.ProcessAttempt,
			LastError: data.ProcessLastError,
		},
	}

	err := repo.selectAttachments(ctx, meeting.ID, &meeting.Attachments)

	if err != nil {
		return nil, err
	}

	return &meeting, nil
}

// List implements [interfaces.MeetingRepository].
func (repo *PgxMeetingRepository) List(
	ctx context.Context, userID domain.UserID,
) ([]*domain.MeetingInfo, error) {
	rows, err := repo.queries.SelectUserMeetings(ctx, userID)

	if err != nil {
		return nil, mapError(err)
	}

	result := make([]*domain.MeetingInfo, 0, len(rows))

	for _, row := range rows {
		info := domain.MeetingInfo{
			ID:        row.ID,
			Name:      row.Name,
			CreatedBy: row.CreatedBy,
			CreatedAt: row.CreatedAt.Time,
		}
		result = append(result, &info)
	}

	return result, nil
}

// Save implements [interfaces.MeetingRepository].
func (repo *PgxMeetingRepository) Save(
	ctx context.Context,
	meeting *domain.Meeting,
) error {
	err := repo.queries.UpdateMeeting(ctx, generated.UpdateMeetingParams{
		ID:               meeting.ID,
		Name:             meeting.Name,
		ProcessState:     meeting.Status.State,
		ProcessStep:      meeting.Status.Step,
		ProcessAttempt:   meeting.Status.Attempt,
		ProcessLastError: meeting.Status.LastError,
	})

	if err != nil {
		return mapError(err)
	}

	return repo.upsertAttachments(ctx, meeting.ID, &meeting.Attachments)
}

// Delete implements [interfaces.MeetingRepository].
func (repo *PgxMeetingRepository) Delete(
	ctx context.Context,
	id domain.MeetingID,
) error {
	// collect the object keys the meeting attachments point to, so
	// their object rows can be removed after the meeting row is gone
	rows, err := repo.queries.SelectMeetingAttachments(ctx, id)

	if err != nil {
		return mapError(err)
	}

	keys := make([]string, 0, len(rows))

	for _, row := range rows {
		keys = append(keys, string(row.ObjectKey))
	}

	if err := repo.queries.DeleteMeeting(ctx, id); err != nil {
		return mapError(err)
	}

	// attachments are removed by the database cascade: delete the
	// object rows that are no longer referenced by any meeting
	if len(keys) > 0 {
		if err := repo.queries.DeleteMeetingObjects(ctx, keys); err != nil {
			return mapError(err)
		}
	}

	return nil
}

func (repo *PgxMeetingRepository) upsertAttachments(
	ctx context.Context,
	meetingID domain.MeetingID,
	attachments *domain.MeetingAttachments,
) error {
	for kind, metadata := range attachments.Iter() {
		params1 := generated.UpsertObjectParams{
			ID: pgtype.UUID{
				Bytes: uuid.New(),
				Valid: true,
			},
			Key:           metadata.Key,
			ContentType:   metadata.ContentType,
			ContentSize:   metadata.Size,
			ContentSha256: metadata.SHA256,
		}
		if err := repo.queries.UpsertObject(ctx, params1); err != nil {
			return mapError(err)
		}

		params2 := generated.UpsertMeetingAttachmentParams{
			MeetingID: meetingID,
			Kind:      kind,
			ObjectKey: metadata.Key,
		}
		if err := repo.queries.UpsertMeetingAttachment(ctx, params2); err != nil {
			return mapError(err)
		}
	}

	return nil
}

func (repo *PgxMeetingRepository) selectAttachments(
	ctx context.Context,
	meetingID domain.MeetingID,
	attachments *domain.MeetingAttachments,
) error {
	rows, err := repo.queries.SelectMeetingAttachments(ctx, meetingID)

	if err != nil {
		return mapError(err)
	}

	for _, row := range rows {
		metadata := domain.ObjectMetadata{
			Key:         row.ObjectKey,
			ContentType: row.ContentType,
			Size:        row.ContentSize,
			SHA256:      row.ContentSha256,
		}

		switch row.Kind {
		case domain.AttachmentKindAudio:
			attachments.Audio = &metadata
		case domain.AttachmentKindTranscription:
			attachments.Transcription = &metadata
		case domain.AttachmentKindSummary:
			attachments.Summary = &metadata
		default:
			repo.logger.Warn("unknown attachment kind", "kind", row.Kind)
		}
	}

	return nil
}

var _ interfaces.MeetingRepository = (*PgxMeetingRepository)(nil)

func NewPgxMeetingRepository(
	logger *slog.Logger,
	db generated.DBTX,
) *PgxMeetingRepository {
	return &PgxMeetingRepository{
		logger:  logger,
		queries: generated.New(db),
	}
}
