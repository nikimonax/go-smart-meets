package worker

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"time"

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

type MeetingProcessParams struct {
	Timeout time.Duration
}

type MeetingProcessWorker struct {
	river.WorkerDefaults[MeetingProcessArgs]
	river.HookDefaults

	params MeetingProcessParams
	logger *slog.Logger

	transcribe *usecase.TranscribeMeetingUseCase
	summary    *usecase.SummaryMeetingUseCase

	meetings interfaces.MeetingRepository
}

// Timeout implements [river.Worker[T]].
func (worker *MeetingProcessWorker) Timeout(*river.Job[MeetingProcessArgs]) time.Duration {
	return worker.params.Timeout
}

// Work implements [river.Worker[T]].
func (worker *MeetingProcessWorker) Work(
	ctx context.Context,
	job *river.Job[MeetingProcessArgs],
) error {
	// https://riverqueue.com/docs/resumable-jobs

	var holder errHolder

	worker.logger.InfoContext(ctx, "meeting processing started",
		"meeting_id", job.Args.MeetingID,
		"job_id", job.ID,
	)

	river.ResumableStep(
		ctx,
		domain.MeetingProcessTranscribeStep.String(),
		nil,
		holder.SaveErr(func(ctx context.Context) error {
			worker.logger.DebugContext(ctx, "running step",
				"meeting_id", job.Args.MeetingID,
				"step", domain.MeetingProcessTranscribeStep.String(),
			)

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
			worker.logger.DebugContext(ctx, "running step",
				"meeting_id", job.Args.MeetingID,
				"step", domain.MeetingProcessSummaryStep.String(),
			)

			return worker.summary.Execute(ctx, dto.SummaryMeeting{
				MeetingID: job.Args.MeetingID,
			})
		}),
	)

	if err := holder.Err(); err != nil {
		worker.logger.ErrorContext(ctx, "meeting processing failed",
			"meeting_id", job.Args.MeetingID,
			"error", err,
		)

		return err
	}

	worker.logger.InfoContext(ctx, "meeting processing finished",
		"meeting_id", job.Args.MeetingID,
	)

	return nil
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
		if errors.Is(err, interfaces.ErrNotFound) {
			// the meeting was deleted while the job was in flight:
			// there is nothing to update anymore
			worker.logger.WarnContext(ctx, "meeting disappeared during processing",
				"meeting_id", args.MeetingID,
			)

			return nil
		}

		worker.logger.ErrorContext(ctx, "meeting processing hook failed",
			"meeting_id", args.MeetingID,
			"error", err,
		)

		return err
	}

	if jobErr == nil {
		meeting.CompleteProcess()

		worker.logger.InfoContext(ctx, "meeting processing completed",
			"meeting_id", args.MeetingID,
		)
	} else {
		isFinal := job.Attempt >= job.MaxAttempts
		meeting.FailProcess(jobErr, isFinal)

		level := slog.LevelWarn

		if isFinal {
			level = slog.LevelError
		}

		worker.logger.Log(ctx, level, "meeting processing attempt failed",
			"meeting_id", args.MeetingID,
			"error", jobErr,
			"attempt", job.Attempt,
			"max_attempts", job.MaxAttempts,
			"final", isFinal,
		)
	}

	return worker.meetings.Save(ctx, meeting)
}

func (worker *MeetingProcessWorker) AttachTo(workers *river.Workers) error {
	return river.AddWorkerSafely(workers, worker)
}

var _ river.Worker[MeetingProcessArgs] = (*MeetingProcessWorker)(nil)
var _ rivertype.HookWorkEnd = (*MeetingProcessWorker)(nil)

func NewMeetingProcessWorker(
	params MeetingProcessParams,
	logger *slog.Logger,
	transcribe *usecase.TranscribeMeetingUseCase,
	summary *usecase.SummaryMeetingUseCase,
	meetings interfaces.MeetingRepository,
) *MeetingProcessWorker {
	return &MeetingProcessWorker{
		params:     params,
		logger:     logger.With("module", "worker", "worker", MeetingProcessKind),
		transcribe: transcribe,
		summary:    summary,
		meetings:   meetings,
	}
}
