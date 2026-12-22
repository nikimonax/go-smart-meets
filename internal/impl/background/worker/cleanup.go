package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
)

const OrphanCleanupKind = "orphan_cleanup"

type OrphanCleanupArgs struct {
	OlderThan time.Duration `json:"older_than"`
}

func (OrphanCleanupArgs) Kind() string {
	return OrphanCleanupKind
}

type OrphanCleanupParams struct {
	Timeout time.Duration
}

type OrphanCleanupWorker struct {
	river.WorkerDefaults[OrphanCleanupArgs]

	params OrphanCleanupParams
	logger *slog.Logger

	cleanup *usecase.OrphanCleanupUseCase
}

// Timeout implements [river.Worker[T]].
func (worker *OrphanCleanupWorker) Timeout(*river.Job[OrphanCleanupArgs]) time.Duration {
	return worker.params.Timeout
}

// Work implements [river.Worker[T]].
func (worker *OrphanCleanupWorker) Work(
	ctx context.Context,
	job *river.Job[OrphanCleanupArgs],
) error {
	worker.logger.InfoContext(ctx, "orphan cleanup started",
		"older_than", job.Args.OlderThan,
	)

	err := worker.cleanup.Execute(ctx, job.Args.OlderThan)

	if err != nil {
		worker.logger.ErrorContext(ctx, "orphan cleanup failed",
			"older_than", job.Args.OlderThan,
			"error", err,
		)

		return err
	}

	worker.logger.InfoContext(ctx, "orphan cleanup finished",
		"older_than", job.Args.OlderThan,
	)

	return nil
}

func (worker *OrphanCleanupWorker) AttachTo(workers *river.Workers) error {
	return river.AddWorkerSafely(workers, worker)
}

var _ river.Worker[OrphanCleanupArgs] = (*OrphanCleanupWorker)(nil)

func NewOrphanCleanupWorker(
	params OrphanCleanupParams,
	logger *slog.Logger,
	cleanup *usecase.OrphanCleanupUseCase,
) *OrphanCleanupWorker {
	return &OrphanCleanupWorker{
		params:  params,
		logger:  logger.With("module", "worker", "worker", OrphanCleanupKind),
		cleanup: cleanup,
	}
}
