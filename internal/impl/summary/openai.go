package summary

import (
	"bytes"
	"context"
	"io"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/shared"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/lib/jsonschema"
)

const summaryPrompt = "Analyze the transcript provided by the user and produce a structured analysis."

type OpenAISummaryClientParams struct {
	Model string
}

type OpenAISummaryClient struct {
	openai openai.Client
	params *OpenAISummaryClientParams
	schema map[string]any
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
		return nil, err
	}

	buf := bytes.NewBufferString(res.Choices[0].Message.Content)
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

	return &OpenAISummaryClient{
		openai: openai,
		params: params,
		schema: schema,
	}, nil
}
