package module

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/impl/repository"
	"github.com/nikimonax/go-smart-meets/internal/impl/security"
)

func UseCaseModule() fx.Option {
	return fx.Module(
		"usecase",
		fx.Provide(
			providePasswordSecurity,
			providePgxUserRepository,
			fx.Private,
		),
		fx.Provide(
			usecase.NewCreateMeetingUseCase,
			usecase.NewRegisterUserUseCase,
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
