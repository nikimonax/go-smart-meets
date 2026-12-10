package worker

import (
	"context"

	"github.com/riverqueue/river"

	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type MeetingProcessArgs struct {
	MeetingID domain.MeetingID `json:"meeting_id"`
}

func (MeetingProcessArgs) Kind() string {
	return "meeting_process"
}

type MeetingProcessWorker struct {
	river.WorkerDefaults[MeetingProcessArgs]
}

// Work implements [river.Worker[T]].
func (worker *MeetingProcessWorker) Work(
	ctx context.Context,
	job *river.Job[MeetingProcessArgs],
) error {
	// https://riverqueue.com/docs/resumable-jobs

	river.ResumableStep(ctx, "transcript", nil, func(ctx context.Context) error {
		// TODO
		return nil
	})

	river.ResumableStep(ctx, "summary", nil, func(ctx context.Context) error {
		// TODO
		return nil
	})

	return nil
}
