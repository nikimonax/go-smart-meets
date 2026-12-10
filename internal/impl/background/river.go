package background

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/impl/background/worker"
)

type PgxRiverBackground struct {
	client *river.Client[pgx.Tx]
	tx     pgx.Tx
}

// SubmitMeetingProcess implements [interfaces.Background].
func (background *PgxRiverBackground) SubmitMeetingProcess(
	ctx context.Context,
	params *dto.MeetingProcessParams,
) error {
	args := worker.MeetingProcessArgs{MeetingID: params.MeetingID}
	// TODO: нужен ли uniq job
	_, err := background.client.InsertTx(ctx, background.tx, args, nil)
	return err
}

var _ interfaces.Background = (*PgxRiverBackground)(nil)

func NewPgxRiverBackground(client *river.Client[pgx.Tx], tx pgx.Tx) *PgxRiverBackground {
	return &PgxRiverBackground{client: client, tx: tx}
}
