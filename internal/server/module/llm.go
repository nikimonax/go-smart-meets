package module

import (
	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/impl/summary"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

func LLMModule() fx.Option {
	return fx.Module(
		"llm",
		fx.Provide(provideSummaryClient),
	)
}

func provideSummaryClient(cfg *config.Config) (interfaces.SummaryClient, error) {
	client, err := summary.NewOpenAISummaryClient(
		openai.NewClient(
			option.WithBaseURL(cfg.LLM.BaseURL),
		),
		&summary.OpenAISummaryClientParams{
			Model: cfg.LLM.Model,
		},
	)

	if err != nil {
		return nil, err
	}

	return client, nil
}
