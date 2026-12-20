package worker

import (
	"context"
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

type OrphanCleanupWorker struct {
	river.WorkerDefaults[OrphanCleanupArgs]

	cleanup *usecase.OrphanCleanupUseCase
}

// Work implements [river.Worker[T]].
func (worker *OrphanCleanupWorker) Work(
	ctx context.Context,
	job *river.Job[OrphanCleanupArgs],
) error {
	return worker.cleanup.Execute(ctx, job.Args.OlderThan)
}

func (worker *OrphanCleanupWorker) AttachTo(workers *river.Workers) error {
	return river.AddWorkerSafely(workers, worker)
}

var _ river.Worker[OrphanCleanupArgs] = (*OrphanCleanupWorker)(nil)

func NewOrphanCleanupWorker(
	cleanup *usecase.OrphanCleanupUseCase,
) *OrphanCleanupWorker {
	return &OrphanCleanupWorker{cleanup: cleanup}
}
