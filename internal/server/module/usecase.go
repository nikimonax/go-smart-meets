package module

import (
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase/helper"
	"github.com/nikimonax/go-smart-meets/internal/impl/auth"
	"github.com/nikimonax/go-smart-meets/internal/impl/background"
	"github.com/nikimonax/go-smart-meets/internal/impl/object"
	"github.com/nikimonax/go-smart-meets/internal/impl/repository"
	"github.com/nikimonax/go-smart-meets/internal/impl/search"
	"github.com/nikimonax/go-smart-meets/internal/impl/security"
	"github.com/nikimonax/go-smart-meets/internal/impl/uow"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

func UseCaseModule() fx.Option {
	return fx.Module(
		"usecase",
		fx.Provide(
			providePasswordSecurity,
			provideRefreshTokenStore,
			provideTokenIssuer,
			provideSearchStrategy,
			provideObjectStorage,
			provideContentTypeDetector,
			provideUploaderConfig,
			providePgxUserRepository,
			providePgxMeetingRepository,
			providePgxUploadRepository,
			providePgxObjectRepository,
			provideUnitOfWork,
		),
		fx.Provide(
			usecase.NewRegisterUserUseCase,
			usecase.NewLoginUserUseCase,
			usecase.NewRefreshUserUseCase,
			usecase.NewLogoutUserUseCase,
			usecase.NewCreateMeetingUseCase,
			usecase.NewTranscribeMeetingUseCase,
			usecase.NewSummaryMeetingUseCase,
			usecase.NewGetMeetingStatusUseCase,
			usecase.NewRetryMeetingUseCase,
			usecase.NewDeleteMeetingUseCase,
			usecase.NewListMeetingsUseCase,
			usecase.NewGetMeetingAttachmentUseCase,
			usecase.NewFindMeetingAttachmentUseCase,
			usecase.NewChatMeetingUseCase,
			usecase.NewOrphanCleanupUseCase,
		),
	)
}

func providePasswordSecurity() interfaces.PasswordSecurity {
	return security.NewPasswordSecurity(
		security.NewArgon2dPasswordHashing(nil),
		security.NewWagslanePasswordValidation(nil),
	)
}

func provideRefreshTokenStore(client *redis.Client) interfaces.RefreshTokenStore {
	return auth.NewRedisRefreshTokenStore(client)
}

func provideTokenIssuer(cfg *config.Config) interfaces.TokenIssuer {
	return auth.NewJWTTokenIssuer(
		cfg.Auth.JWTSecret,
		cfg.Auth.AccessTokenTTL,
		cfg.Auth.RefreshTokenTTL,
	)
}

func provideSearchStrategy() interfaces.SearchStrategy {
	return search.NewGrepSearchStrategy()
}

func provideObjectStorage(
	objects *object.S3ObjectStorage,
) interfaces.ObjectStorage {
	return objects
}

func provideContentTypeDetector() interfaces.ContentTypeDetector {
	return object.NewMimetypeContentTypeDetector()
}

func provideUploaderConfig(cfg *config.Config) helper.UploaderConfig {
	return helper.UploaderConfig{MaxSize: cfg.Uploads.MaxSize}
}

func providePgxUserRepository(
	pool *pgxpool.Pool,
) interfaces.UserRepository {
	return repository.NewPgxUserRepository(pool)
}

func providePgxMeetingRepository(
	logger *slog.Logger,
	pool *pgxpool.Pool,
) interfaces.MeetingRepository {
	return repository.NewPgxMeetingRepository(logger, pool)
}

func providePgxUploadRepository(
	pool *pgxpool.Pool,
) interfaces.UploadRepository {
	return repository.NewPgxUploadRepository(pool)
}

func providePgxObjectRepository(
	pool *pgxpool.Pool,
) interfaces.ObjectRepository {
	return repository.NewPgxObjectRepository(pool)
}

func provideUnitOfWork(
	logger *slog.Logger,
	cfg *config.Config,
	pool *pgxpool.Pool,
) (interfaces.UnitOfWork, error) {
	// insert-only client
	// https://riverqueue.com/docs/insert-only-clients
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})

	if err != nil {
		return nil, err
	}

	return uow.NewPgxUnitOfWork(pool, uow.Factories{
		Uploads: func(tx pgx.Tx) interfaces.UploadRepository {
			return repository.NewPgxUploadRepository(tx)
		},
		Meetings: func(tx pgx.Tx) interfaces.MeetingRepository {
			return repository.NewPgxMeetingRepository(logger, tx)
		},
		Background: func(tx pgx.Tx) interfaces.Background {
			return background.NewPgxRiverBackground(
				client, tx, background.MeetingProcessSubmitParams{
					MaxAttempts: cfg.Jobs.MeetingProcess.MaxAttempts,
				},
			)
		},
	}), nil
}
