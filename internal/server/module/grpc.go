package module

import (
	"context"
	"errors"
	"log/slog"
	"net"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/auth"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/logging"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/selector"
	"go.uber.org/fx"
	"google.golang.org/grpc"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/impl/service"
	"github.com/nikimonax/go-smart-meets/internal/lib/fxutil"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

type grpcServerAdapter struct {
	wrapped *grpc.Server
}

// Serve implements [server].
func (adapter *grpcServerAdapter) Serve(l net.Listener) error {
	err := adapter.wrapped.Serve(l)

	if errors.Is(err, grpc.ErrServerStopped) {
		return nil
	}

	return err
}

// Shutdown implements [server].
func (adapter *grpcServerAdapter) Shutdown(_ context.Context) error {
	adapter.wrapped.GracefulStop()
	return nil
}

var _ fxutil.Server = (*grpcServerAdapter)(nil)

func GrpcModule() fx.Option {
	return fx.Module(
		"grpc",
		fx.Provide(
			provideGrpcServer,
			fx.Private,
		),
		fx.Decorate(
			setupGrpcServer,
		),
		fx.Invoke(
			registerGrpcServerLifecycle,
		),
	)
}

// https://github.com/grpc-ecosystem/go-grpc-middleware/blob/main/interceptors/logging/examples/slog/example_test.go
func interceptorLogger(l *slog.Logger) logging.Logger {
	return logging.LoggerFunc(func(
		ctx context.Context,
		lvl logging.Level,
		msg string,
		fields ...any,
	) {
		l.Log(ctx, slog.Level(lvl), msg, fields...)
	})
}

func provideGrpcServer(
	logger *slog.Logger,
	issuer interfaces.TokenIssuer,
) *grpc.Server {
	grpcLogger := interceptorLogger(logger.With("module", "grpc"))
	grpcAuth := service.AuthInterceptor(issuer)

	return grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			logging.UnaryServerInterceptor(grpcLogger),
			selector.UnaryServerInterceptor(
				auth.UnaryServerInterceptor(grpcAuth),
				selector.MatchFunc(service.MatchNotPublic),
			),
		),
		grpc.ChainStreamInterceptor(
			logging.StreamServerInterceptor(grpcLogger),
			selector.StreamServerInterceptor(
				auth.StreamServerInterceptor(grpcAuth),
				selector.MatchFunc(service.MatchNotPublic),
			),
		),
	)
}

func setupGrpcServer(
	server *grpc.Server,
	register *usecase.RegisterUserUseCase,
	login *usecase.LoginUserUseCase,
	refresh *usecase.RefreshUserUseCase,
	logout *usecase.LogoutUserUseCase,
	upload *usecase.CreateMeetingUseCase,
	status *usecase.GetMeetingStatusUseCase,
	retry *usecase.RetryMeetingUseCase,
	deletion *usecase.DeleteMeetingUseCase,
	list *usecase.ListMeetingsUseCase,
	attachments *usecase.GetMeetingAttachmentUseCase,
	find *usecase.FindMeetingAttachmentUseCase,
	chat *usecase.ChatMeetingUseCase,
) *grpc.Server {
	service.NewUserService(
		register,
		login,
		refresh,
		logout,
	).AttachTo(server)

	service.NewMeetingService(
		upload,
		status,
		retry,
		deletion,
		list,
		attachments,
		find,
		chat,
	).AttachTo(server)

	return server
}

func registerGrpcServerLifecycle(
	lc fx.Lifecycle,
	shutdowner fx.Shutdowner,
	logger *slog.Logger,
	cfg *config.Config,
	srv *grpc.Server,
) {
	fxutil.RegisterServerLifecycle(
		lc, shutdowner,
		&grpcServerAdapter{wrapped: srv},
		fxutil.ServerConfig{
			Logger:  logger.With("module", "grpc"),
			Network: "tcp",
			Address: cfg.GRPC.Address(),
		},
	)
}
