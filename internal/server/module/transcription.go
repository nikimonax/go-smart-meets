package module

import (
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

func provideTranscriptionClient(cfg *config.Config) interfaces.TranscriptionClient {
	return transcript.NewWhisperAdapter(
		// TODO: logging
		transcript.NewWhisperClient(cfg.Whisper.URL(), new(http.Client)),
	)
}
