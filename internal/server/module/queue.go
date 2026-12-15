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
)

// depends on database module
func QueueModule() fx.Option {
	return fx.Module(
		"queue",
		fx.Provide(
			worker.NewMeetingProcessWorker,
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

func provideRiverClient(
	logger *slog.Logger,
	pool *pgxpool.Pool,
	workers *river.Workers,
	meetingProcess *worker.MeetingProcessWorker,
) (*river.Client[pgx.Tx], error) {
	return river.NewClient(riverpgxv5.New(pool), &river.Config{
		Hooks: []rivertype.Hook{meetingProcess},
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 20},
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
) (*river.Workers, error) {
	if err := meetingProcess.AttachTo(workers); err != nil {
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
