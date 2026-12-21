package module

import (
	"context"
	"log/slog"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/impl/agent"
	"github.com/nikimonax/go-smart-meets/internal/impl/summary"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

func LLMModule() fx.Option {
	return fx.Module(
		"llm",
		fx.Provide(
			provideSummaryClient,
			provideMeetingAgent,
		),
	)
}

func provideSummaryClient(
	logger *slog.Logger,
	cfg *config.Config,
) (interfaces.SummaryClient, error) {
	if cfg.LLM.Mock {
		return summary.NewMockSummaryClient(
			&summary.MockSummary,
			summary.MockFailures,
		), nil
	}

	options := []option.RequestOption{
		option.WithBaseURL(cfg.LLM.BaseURL),
	}

	if cfg.LLM.APIKey != "" {
		options = append(options, option.WithAPIKey(cfg.LLM.APIKey))
	}

	client, err := summary.NewOpenAISummaryClient(
		openai.NewClient(options...),
		&summary.OpenAISummaryClientParams{
			Model:  cfg.LLM.Model,
			Logger: logger.With("module", "llm", "client", "summary"),
		},
	)

	if err != nil {
		return nil, err
	}

	return client, nil
}

func provideMeetingAgent(
	meetings interfaces.MeetingRepository,
	objects interfaces.ObjectStorage,
	search interfaces.SearchStrategy,
	cfg *config.Config,
) (interfaces.MeetingAgentClient, error) {
	if cfg.LLM.Mock {
		return agent.NewMockMeetingAgentClient(
			agent.MockResponse,
			agent.MockFailures,
		), nil
	}

	return agent.NewMeetingAgent(
		context.Background(),
		agent.Deps{
			Meetings: meetings,
			Objects:  objects,
			Search:   search,
		},
		&agent.MeetingAgentConfig{
			BaseURL: cfg.LLM.BaseURL,
			APIKey:  cfg.LLM.APIKey,
			Model:   cfg.LLM.Model,
		},
	)
}
