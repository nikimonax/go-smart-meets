package worker

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

const MeetingProcessKind = "meeting_process"

type MeetingProcessArgs struct {
	MeetingID domain.MeetingID `json:"meeting_id"`
}

func (MeetingProcessArgs) Kind() string {
	return MeetingProcessKind
}

type MeetingProcessWorker struct {
	river.WorkerDefaults[MeetingProcessArgs]
	river.HookDefaults

	logger *slog.Logger

	transcribe *usecase.TranscribeMeetingUseCase
	summary    *usecase.SummaryMeetingUseCase

	meetings interfaces.MeetingRepository
}

// Work implements [river.Worker[T]].
func (worker *MeetingProcessWorker) Work(
	ctx context.Context,
	job *river.Job[MeetingProcessArgs],
) error {
	// https://riverqueue.com/docs/resumable-jobs

	var holder errHolder

	river.ResumableStep(
		ctx,
		domain.MeetingProcessTranscribeStep.String(),
		nil,
		holder.SaveErr(func(ctx context.Context) error {
			return worker.transcribe.Execute(ctx, dto.TranscribeMeeting{
				MeetingID: job.Args.MeetingID,
			})
		}),
	)

	river.ResumableStep(
		ctx,
		domain.MeetingProcessSummaryStep.String(),
		nil,
		holder.SaveErr(func(ctx context.Context) error {
			return worker.summary.Execute(ctx, dto.SummaryMeeting{
				MeetingID: job.Args.MeetingID,
			})
		}),
	)

	return holder.Err()
}

// WorkEnd implements [rivertype.HookWorkEnd].
func (worker *MeetingProcessWorker) WorkEnd(
	ctx context.Context,
	job *rivertype.JobRow,
	jobErr error,
) error {
	if job.Kind != MeetingProcessKind {
		return nil
	}

	var args MeetingProcessArgs

	if err := json.Unmarshal(job.EncodedArgs, &args); err != nil {
		return err
	}

	meeting, err := worker.meetings.Get(ctx, args.MeetingID)

	if err != nil {
		return err
	}

	if jobErr == nil {
		meeting.CompleteProcess()
	} else {
		isFinal := job.Attempt >= job.MaxAttempts
		meeting.FailProcess(jobErr, isFinal)
	}

	return worker.meetings.Save(ctx, meeting)
}

func (worker *MeetingProcessWorker) AttachTo(workers *river.Workers) error {
	return river.AddWorkerSafely(workers, worker)
}

var _ river.Worker[MeetingProcessArgs] = (*MeetingProcessWorker)(nil)
var _ rivertype.HookWorkEnd = (*MeetingProcessWorker)(nil)

func NewMeetingProcessWorker(
	logger *slog.Logger,
	transcribe *usecase.TranscribeMeetingUseCase,
	summary *usecase.SummaryMeetingUseCase,
	meetings interfaces.MeetingRepository,
) *MeetingProcessWorker {
	return &MeetingProcessWorker{
		logger:     logger,
		transcribe: transcribe,
		summary:    summary,
		meetings:   meetings,
	}
}
