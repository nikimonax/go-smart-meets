package module

import (
	"log/slog"
	"net/http"

	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/impl/speech"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

func TranscriptionModule() fx.Option {
	return fx.Module(
		"transcription",
		fx.Provide(provideSpeechClient),
	)
}

func provideSpeechClient(
	cfg *config.Config,
	logger *slog.Logger,
) interfaces.SpeechClient {
	if cfg.Speech.Mock {
		return speech.NewMockSpeechClient(
			speech.MockResponse,
			speech.MockFailures,
		)
	}

	client := &http.Client{
		Transport: speech.NewLoggingTransport(
			logger.With("module", "transcription", "package", "whisper"),
			http.DefaultTransport,
		),
	}

	return speech.NewWhisperAdapter(
		speech.NewWhisperClient(cfg.Speech.URL(), client),
	)
}
