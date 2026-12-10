package module

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"

	"go.uber.org/fx"

	sloghttp "github.com/samber/slog-http"

	"github.com/nikimonax/go-smart-meets/internal/lib/fxutil"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

type httpServerAdapter struct {
	wrapped *http.Server
}

// Serve implements [fxutil.Server].
func (adapter *httpServerAdapter) Serve(ln net.Listener) error {
	err := adapter.wrapped.Serve(ln)

	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}

	return err
}

// Shutdown implements [fxutil.Server].
func (adapter *httpServerAdapter) Shutdown(ctx context.Context) error {
	return adapter.wrapped.Shutdown(ctx)
}

var _ fxutil.Server = (*httpServerAdapter)(nil)

// depends on *config.Config
func HTTPModule() fx.Option {
	return fx.Module(
		"http",
		fx.Provide(
			provideHTTPMux,
		),
		fx.Provide(
			provideHTTPHandler,
			provideHTTPServer,
			fx.Private,
		),
		fx.Invoke(
			registerHTTPServerLifecycle,
		),
	)
}

func provideHTTPMux() *http.ServeMux {
	return http.NewServeMux()
}

func provideHTTPHandler(
	mux *http.ServeMux,
	logger *slog.Logger,
) http.Handler {
	logger = logger.With("module", "http")

	config := sloghttp.Config{
		DefaultLevel:     slog.LevelInfo,
		ClientErrorLevel: slog.LevelWarn,
		ServerErrorLevel: slog.LevelError,
	}

	handler := sloghttp.Recovery(mux)
	handler = sloghttp.NewWithConfig(logger, config)(handler)

	return handler
}

func provideHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{Handler: handler}
}

func registerHTTPServerLifecycle(
	lc fx.Lifecycle,
	shutdowner fx.Shutdowner,
	logger *slog.Logger,
	cfg *config.Config,
	srv *http.Server,
) {
	fxutil.RegisterServerLifecycle(
		lc, shutdowner,
		&httpServerAdapter{wrapped: srv},
		fxutil.ServerConfig{
			Logger:  logger.With("module", "http"),
			Network: "tcp",
			Address: cfg.HTTP.Address(),
		},
	)
}
