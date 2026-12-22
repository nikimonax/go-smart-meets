package summary

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/shared"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/lib/jsonschema"
)

const summaryPrompt = "Analyze the transcript provided by the user and produce a structured analysis."

type OpenAISummaryClientParams struct {
	Model string

	Logger *slog.Logger
}

type OpenAISummaryClient struct {
	openai openai.Client
	params *OpenAISummaryClientParams
	schema map[string]any
	logger *slog.Logger
}

// Summary implements [interfaces.SummaryClient].
func (client *OpenAISummaryClient) Summary(
	ctx context.Context,
	text io.Reader,
) (io.ReadCloser, error) {
	full, err := io.ReadAll(text)

	if err != nil {
		return nil, err
	}

	start := time.Now()

	client.logger.InfoContext(ctx, "summarization started",
		"model", client.params.Model,
		"input_bytes", len(full),
	)

	res, err := client.openai.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: client.params.Model,
		Messages: []openai.ChatCompletionMessageParamUnion{
			{
				OfSystem: &openai.ChatCompletionSystemMessageParam{
					Content: openai.ChatCompletionSystemMessageParamContentUnion{
						OfString: openai.String(summaryPrompt),
					},
				},
			},
			{
				OfUser: &openai.ChatCompletionUserMessageParam{
					Content: openai.ChatCompletionUserMessageParamContentUnion{
						OfString: openai.String(string(full)),
					},
				},
			},
		},
		ResponseFormat: openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
				JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
					Name:        "meeting_summary",
					Description: openai.String("Structured analysis of a meeting transcript"),
					Schema:      client.schema,
					Strict:      openai.Bool(true),
				},
			},
		},
	})

	if err != nil {
		client.logger.ErrorContext(ctx, "summarization failed",
			"model", client.params.Model,
			"error", err,
		)

		return nil, err
	}

	if len(res.Choices) == 0 {
		client.logger.ErrorContext(ctx, "summarization returned no choices",
			"model", client.params.Model,
		)

		return nil, fmt.Errorf("openai: no choices in completion response")
	}

	content := res.Choices[0].Message.Content

	client.logger.InfoContext(ctx, "summarization finished",
		"model", client.params.Model,
		"duration", time.Since(start),
		"output_bytes", len(content),
	)

	buf := bytes.NewBufferString(content)
	return io.NopCloser(buf), nil
}

var _ interfaces.SummaryClient = (*OpenAISummaryClient)(nil)

func NewOpenAISummaryClient(
	openai openai.Client,
	params *OpenAISummaryClientParams,
) (*OpenAISummaryClient, error) {
	schema, err := jsonschema.Generate[domain.MeetingSummary]()

	if err != nil {
		return nil, err
	}

	logger := params.Logger

	if logger == nil {
		logger = slog.Default()
	}

	return &OpenAISummaryClient{
		openai: openai,
		params: params,
		schema: schema,
		logger: logger,
	}, nil
}
