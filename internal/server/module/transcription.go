package module

import (
	"log/slog"
	"net/http"

	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/impl/transcript"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

func TranscriptionModule() fx.Option {
	return fx.Module(
		"transcription",
		fx.Provide(provideTranscriptionClient),
	)
}

func provideTranscriptionClient(
	cfg *config.Config,
	logger *slog.Logger,
) interfaces.TranscriptionClient {
	client := &http.Client{
		Transport: transcript.NewLoggingTransport(
			logger.With("module", "transcription", "package", "whisper"),
			http.DefaultTransport,
		),
	}

	return transcript.NewWhisperAdapter(
		transcript.NewWhisperClient(cfg.Whisper.URL(), client),
	)
}
