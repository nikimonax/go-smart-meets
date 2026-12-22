package logging

import (
	"log/slog"
	"os"
	"time"

	"go.uber.org/fx/fxevent"

	"github.com/lmittmann/tint"
)

const (
	EnvDev  = "dev"
	EnvProd = "prod"
)

func New(env string, level slog.Level) *slog.Logger {
	var handler slog.Handler

	if env == EnvProd {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			Level: level,
		})
	} else {
		handler = tint.NewTextHandler(os.Stdout, &tint.Options{
			Level:      level,
			TimeFormat: time.Kitchen,
		})
	}

	return slog.New(handler)
}

func NewFxLogger(logger *slog.Logger) fxevent.Logger {
	fxLogger := &fxevent.SlogLogger{
		Logger: logger.With("package", "fx"),
	}
	fxLogger.UseLogLevel(slog.LevelDebug)
	return fxLogger
}
