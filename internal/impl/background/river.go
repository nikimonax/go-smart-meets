package background

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/background/worker"
	"github.com/nikimonax/go-smart-meets/internal/impl/database/generated"
)

type PgxRiverBackground struct {
	client  *river.Client[pgx.Tx]
	tx      pgx.Tx
	queries *generated.Queries
}

// SubmitMeetingProcess implements [interfaces.Background].
func (background *PgxRiverBackground) SubmitMeetingProcess(
	ctx context.Context,
	meetingID domain.MeetingID,
) error {
	args := worker.MeetingProcessArgs{MeetingID: meetingID}
	_, err := background.client.InsertTx(ctx, background.tx, args, nil)
	return err
}

var _ interfaces.Background = (*PgxRiverBackground)(nil)

func NewPgxRiverBackground(
	client *river.Client[pgx.Tx],
	tx pgx.Tx,
) *PgxRiverBackground {
	return &PgxRiverBackground{
		client:  client,
		tx:      tx,
		queries: generated.New(tx),
	}
}
