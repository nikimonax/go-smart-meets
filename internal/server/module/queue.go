package module

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/impl/background/worker"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

// depends on database and object storage modules
func QueueModule() fx.Option {
	return fx.Module(
		"queue",
		fx.Provide(
			worker.NewMeetingProcessWorker,
			worker.NewOrphanCleanupWorker,
			provideMeetingProcessWorkerParams,
			provideOrphanCleanupWorkerParams,
			provideRiverWorkers,
			provideRiverClient,
		),
		fx.Decorate(
			setupRiverWorkers,
		),
		fx.Invoke(
			registerRiverClientLifecycle,
		),
	)
}

func provideRiverWorkers() *river.Workers {
	return river.NewWorkers()
}

func provideMeetingProcessWorkerParams(
	cfg *config.Config,
) worker.MeetingProcessParams {
	return worker.MeetingProcessParams{
		Timeout: cfg.Jobs.MeetingProcess.Timeout,
	}
}

func provideOrphanCleanupWorkerParams(
	cfg *config.Config,
) worker.OrphanCleanupParams {
	return worker.OrphanCleanupParams{
		Timeout: cfg.Jobs.OrphanCleanup.Timeout,
	}
}

func provideRiverClient(
	logger *slog.Logger,
	cfg *config.Config,
	pool *pgxpool.Pool,
	workers *river.Workers,
	meetingProcess *worker.MeetingProcessWorker,
) (*river.Client[pgx.Tx], error) {
	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		Hooks: []rivertype.Hook{meetingProcess},
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 20},
		},
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(
				river.PeriodicInterval(cfg.Jobs.OrphanCleanup.Interval),
				func() (river.JobArgs, *river.InsertOpts) {
					args := worker.OrphanCleanupArgs{
						OlderThan: cfg.Jobs.OrphanCleanup.OlderThan,
					}
					opts := &river.InsertOpts{
						MaxAttempts: cfg.Jobs.OrphanCleanup.MaxAttempts,
					}
					return args, opts
				},
				&river.PeriodicJobOpts{
					RunOnStart: cfg.Jobs.OrphanCleanup.RunOnStart,
				},
			),
		},
		Logger: logger.With(
			"module", "queue",
			"package", "river",
		),
		Workers: workers,
	})
}

func setupRiverWorkers(
	workers *river.Workers,
	meetingProcess *worker.MeetingProcessWorker,
	orphanCleanup *worker.OrphanCleanupWorker,
) (*river.Workers, error) {
	if err := meetingProcess.AttachTo(workers); err != nil {
		return nil, err
	}

	if err := orphanCleanup.AttachTo(workers); err != nil {
		return nil, err
	}

	return workers, nil
}

func registerRiverClientLifecycle(
	lc fx.Lifecycle,
	runCtx runtimeContext,
	client *river.Client[pgx.Tx],
) {
	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			return client.Start(runCtx)
		},
		OnStop: client.Stop,
	})
}
