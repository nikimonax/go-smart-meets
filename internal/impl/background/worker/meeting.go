package worker

import (
	"context"

	"github.com/riverqueue/river"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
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

	transcribe *usecase.TranscribeMeetingUseCase
	summary    *usecase.SummaryMeetingUseCase
}

// Work implements [river.Worker[T]].
func (worker *MeetingProcessWorker) Work(
	ctx context.Context,
	job *river.Job[MeetingProcessArgs],
) error {
	// https://riverqueue.com/docs/resumable-jobs

	river.ResumableStep(ctx, "transcribe", nil, func(ctx context.Context) error {
		return worker.transcribe.Execute(ctx, dto.TranscribeMeeting{
			MeetingID: job.Args.MeetingID,
		})
	})

	river.ResumableStep(ctx, "summary", nil, func(ctx context.Context) error {
		return worker.summary.Execute(ctx, dto.SummaryMeeting{
			MeetingID: job.Args.MeetingID,
		})
	})

	return nil
}

func (worker *MeetingProcessWorker) AttachTo(workers *river.Workers) error {
	return river.AddWorkerSafely(workers, worker)
}

func NewMeetingProcessWorker(
	transcribe *usecase.TranscribeMeetingUseCase,
	summary *usecase.SummaryMeetingUseCase,
) *MeetingProcessWorker {
	return &MeetingProcessWorker{
		transcribe: transcribe,
		summary:    summary,
	}
}
