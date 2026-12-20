package server

import (
	"log/slog"
	"os"
	"time"

	"go.uber.org/fx"

	"github.com/davecgh/go-spew/spew"
	"github.com/lmittmann/tint"

	"github.com/nikimonax/go-smart-meets/internal/server/config"
	"github.com/nikimonax/go-smart-meets/internal/server/module"
	"github.com/nikimonax/go-smart-meets/internal/shared/logging"
)

func New(cfg *config.Config) *fx.App {
	logger := slog.New(
		tint.NewTextHandler(os.Stdout, &tint.Options{
			// Level:      slog.LevelDebug,
			TimeFormat: time.Kitchen,
		}),
	)
	slog.SetDefault(logger)

	spew.Dump(cfg)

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
