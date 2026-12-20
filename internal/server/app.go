package server

import (
	"log/slog"

	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/server/config"
	"github.com/nikimonax/go-smart-meets/internal/server/module"
	"github.com/nikimonax/go-smart-meets/internal/shared/logging"
)

func New(cfg *config.Config) *fx.App {
	logger := logging.New(cfg.Logging.Env, cfg.Logging.SlogLevel())
	slog.SetDefault(logger)

	return fx.New(
		fx.Supply(cfg),
		fx.Supply(logger),
		module.CoreModule(),
		module.DatabaseModule(),
		module.CacheModule(),
		module.ObjectStorageModule(),
		module.TranscriptionModule(),
		module.LLMModule(),
		module.UseCaseModule(),
		module.QueueModule(),
		module.QueueUIModule(),
		module.HTTPModule(),
		module.GrpcModule(),
		fx.WithLogger(logging.NewFxLogger),
	)
}
