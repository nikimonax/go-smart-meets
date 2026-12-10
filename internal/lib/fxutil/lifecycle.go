package fxutil

import (
	"context"
	"log/slog"
	"net"

	"go.uber.org/fx"
)

type Server interface {
	Serve(net.Listener) error
	Shutdown(context.Context) error
}

type ServerConfig struct {
	net.ListenConfig
	Logger *slog.Logger

	Network string
	Address string

	ErrExitCode int
}

func (cfg *ServerConfig) Listen(ctx context.Context) (net.Listener, error) {
	return cfg.ListenConfig.Listen(ctx, cfg.Network, cfg.Address)
}

func RegisterServerLifecycle(
	lc fx.Lifecycle,
	shutdowner fx.Shutdowner,
	server Server,
	config ServerConfig,
) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			ln, err := config.Listen(ctx)

			if err != nil {
				return err
			}

			go func() {
				if err := server.Serve(ln); err != nil {
					if config.Logger != nil {
						config.Logger.Error("serve failed", "err", err)
					}

					_ = shutdowner.Shutdown(fx.ExitCode(config.ErrExitCode))
				}
			}()

			if config.Logger != nil {
				config.Logger.Info("server started", "address", ln.Addr().String())
			}

			return nil
		},
		OnStop: func(ctx context.Context) error {
			if err := server.Shutdown(ctx); err != nil {
				if config.Logger != nil {
					config.Logger.Error("shutdown failed", "err", err)
				}

				return err
			}

			if config.Logger != nil {
				config.Logger.Info("server stopped")
			}

			return nil
		},
	})
}
