package module

import (
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/impl/background"
	"github.com/nikimonax/go-smart-meets/internal/impl/object"
	"github.com/nikimonax/go-smart-meets/internal/impl/repository"
	"github.com/nikimonax/go-smart-meets/internal/impl/security"
	"github.com/nikimonax/go-smart-meets/internal/impl/uow"
)

func UseCaseModule() fx.Option {
	return fx.Module(
		"usecase",
		fx.Provide(
			providePasswordSecurity,
			provideObjectStorage,
			providePgxUserRepository,
			provideUnitOfWork,
			fx.Private,
		),
		fx.Provide(
			usecase.NewRegisterUserUseCase,
			usecase.NewCreateMeetingUseCase,
			usecase.NewTranscribeMeetingUseCase,
			usecase.NewSummaryMeetingUseCase,
		),
	)
}

func providePasswordSecurity() interfaces.PasswordSecurity {
	return security.NewPasswordSecurity(
		security.NewArgon2dPasswordHashing(nil),
		security.NewWagslanePasswordValidation(nil),
	)
}

func providePgxUserRepository(pool *pgxpool.Pool) interfaces.UserRepository {
	return repository.NewPgxUserRepository(pool)
}

func provideUnitOfWork(
	logger *slog.Logger,
	client *river.Client[pgx.Tx],
	pool *pgxpool.Pool,
) interfaces.UnitOfWork {
	return uow.NewPgxUnitOfWork(pool, uow.Factories{
		Uploads: func(tx pgx.Tx) interfaces.UploadRepository {
			return repository.NewPgxUploadRepository(tx)
		},
		Meetings: func(tx pgx.Tx) interfaces.MeetingRepository {
			return repository.NewPgxMeetingRepository(logger, tx)
		},
		Background: func(tx pgx.Tx) interfaces.Background {
			return background.NewPgxRiverBackground(client, tx)
		},
	})
}

func provideObjectStorage(
	objects *object.S3ObjectStorage,
) interfaces.ObjectStorage {
	return objects
}
