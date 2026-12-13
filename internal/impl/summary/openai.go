package summary

import (
	"bytes"
	"context"
	"io"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"

	"github.com/openai/openai-go/v4"
)

type OpenAISummaryClientParams struct {
	Model string
}

type OpenAISummaryClient struct {
	openai openai.Client
	params *OpenAISummaryClientParams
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
						OfString: openai.String("summarize content below"),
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
	})

	if err != nil {
		return nil, err
	}

	buf := bytes.NewBuffer([]byte(res.Choices[0].Message.Content))
	return io.NopCloser(buf), nil
}

var _ interfaces.SummaryClient = (*OpenAISummaryClient)(nil)

func NewOpenAISummaryClient(
	openai openai.Client,
	params *OpenAISummaryClientParams,
) *OpenAISummaryClient {
	return &OpenAISummaryClient{
		openai: openai,
		params: params,
	}
}
