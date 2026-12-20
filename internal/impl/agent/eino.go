package agent

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

const systemPrompt = `You are an assistant that answers questions about a single meeting.
Use the provided tools to gather the meeting's data before answering:
- get_meeting_info for general meeting information,
- get_summary for the structured summary,
- get_transcription for the full transcript,
- search_transcription to find specific mentions by exact keyword.
Base your answer only on the data returned by the tools, and answer in the
language of the meeting. If the data does not contain the answer, say so.`

// DefaultMaxSteps limits the model-tool iteration count of the ReAct loop.
const DefaultMaxSteps = 12

const maxTranscriptionChars = 20_000
const maxSummaryChars = 4_000
const maxSearchMatches = 50

type MeetingAgentConfig struct {
	BaseURL string
	APIKey  string
	Model   string
	MaxStep int
}

type Deps struct {
	Meetings interfaces.MeetingRepository
	Objects  interfaces.ObjectStorage
	Search   interfaces.SearchStrategy
}

type MeetingAgent struct {
	react *react.Agent
	deps  Deps
}

var _ interfaces.MeetingAgentClient = (*MeetingAgent)(nil)

// Chat implements [interfaces.MeetingAgentClient].
func (agent *MeetingAgent) Chat(
	ctx context.Context,
	userID domain.UserID,
	meetingID domain.MeetingID,
	question string,
) (string, error) {
	message, err := agent.react.Generate(
		WithUserID(WithMeetingID(ctx, meetingID), userID),
		[]*schema.Message{schema.UserMessage(question)},
	)

	if err != nil {
		return "", fmt.Errorf("meeting agent: %w", err)
	}

	return message.Content, nil
}

func NewMeetingAgent(
	ctx context.Context,
	deps Deps,
	cfg *MeetingAgentConfig,
) (*MeetingAgent, error) {
	model, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		BaseURL: cfg.BaseURL,
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
	})

	if err != nil {
		return nil, fmt.Errorf("create chat model: %w", err)
	}

	tools, err := newMeetingTools(deps)

	if err != nil {
		return nil, err
	}

	maxStep := cfg.MaxStep

	if maxStep <= 0 {
		maxStep = DefaultMaxSteps
	}

	reactAgent, err := react.NewAgent(ctx, &react.AgentConfig{
		ToolCallingModel: model,
		ToolsConfig:      compose.ToolsNodeConfig{Tools: tools},
		MaxStep:          maxStep,
		MessageModifier: func(
			_ context.Context,
			input []*schema.Message,
		) []*schema.Message {
			return append(
				[]*schema.Message{schema.SystemMessage(systemPrompt)},
				input...,
			)
		},
	})

	if err != nil {
		return nil, fmt.Errorf("create react agent: %w", err)
	}

	return &MeetingAgent{react: reactAgent, deps: deps}, nil
}

type meetingIDContextKey struct{}

// WithMeetingID stores the meeting the agent is asked about in the context,
// so the tools operate on the same meeting without the model supplying it.
func WithMeetingID(ctx context.Context, id domain.MeetingID) context.Context {
	return context.WithValue(ctx, meetingIDContextKey{}, id)
}

func MeetingIDFromContext(ctx context.Context) (domain.MeetingID, error) {
	id, ok := ctx.Value(meetingIDContextKey{}).(domain.MeetingID)

	if !ok {
		return domain.MeetingID{}, fmt.Errorf("no meeting id in context")
	}

	return id, nil
}

type userIDContextKey struct{}

// WithUserID stores the user asking about the meeting in the context,
// so the tools only read data of the meetings the user owns.
func WithUserID(ctx context.Context, id domain.UserID) context.Context {
	return context.WithValue(ctx, userIDContextKey{}, id)
}

func UserIDFromContext(ctx context.Context) (domain.UserID, error) {
	id, ok := ctx.Value(userIDContextKey{}).(domain.UserID)

	if !ok {
		return domain.UserID{}, fmt.Errorf("no user id in context")
	}

	return id, nil
}

// meetingTools implements the tools the ReAct agent can call to inspect
// the meeting's data. The meeting itself is taken from the context.
type meetingTools struct {
	Deps
}

func newMeetingTools(deps Deps) ([]tool.BaseTool, error) {
	tools := &meetingTools{Deps: deps}

	info, err := utils.InferTool(
		"get_meeting_info",
		"Get general information about the meeting: name, processing state and creation time.",
		tools.getMeetingInfo,
	)

	if err != nil {
		return nil, fmt.Errorf("create get_meeting_info tool: %w", err)
	}

	transcription, err := utils.InferTool(
		"get_transcription",
		"Get the full transcription of the meeting audio.",
		tools.getTranscription,
	)

	if err != nil {
		return nil, fmt.Errorf("create get_transcription tool: %w", err)
	}

	summary, err := utils.InferTool(
		"get_summary",
		"Get the structured summary of the meeting as JSON with title, summary, topics and decisions.",
		tools.getSummary,
	)

	if err != nil {
		return nil, fmt.Errorf("create get_summary tool: %w", err)
	}

	search, err := utils.InferTool(
		"search_transcription",
		"Search the meeting transcription for lines containing the exact query. Useful to find specific mentions without reading the whole transcript.",
		tools.searchTranscription,
	)

	if err != nil {
		return nil, fmt.Errorf("create search_transcription tool: %w", err)
	}

	return []tool.BaseTool{info, transcription, summary, search}, nil
}

type getMeetingInfoParams struct{}

func (tools *meetingTools) getMeetingInfo(
	ctx context.Context,
	_ *getMeetingInfoParams,
) (string, error) {
	meeting, err := tools.getMeeting(ctx)

	if err != nil {
		return "", err
	}

	return fmt.Sprintf(
		"Name: %s\nState: %s\nStep: %s\nCreatedAt: %s",
		meeting.Name,
		meeting.Status.State,
		meeting.Status.Step,
		meeting.CreatedAt.Format("2006-01-02 15:04"),
	), nil
}

func (tools *meetingTools) getTranscription(
	ctx context.Context,
	_ *getMeetingInfoParams,
) (string, error) {
	content, err := tools.attachment(ctx, domain.AttachmentKindTranscription)

	if err != nil {
		return "", err
	}

	return truncate(content, maxTranscriptionChars), nil
}

func (tools *meetingTools) getSummary(
	ctx context.Context,
	_ *getMeetingInfoParams,
) (string, error) {
	content, err := tools.attachment(ctx, domain.AttachmentKindSummary)

	if err != nil {
		return "", err
	}

	return truncate(content, maxSummaryChars), nil
}

type searchTranscriptionParams struct {
	Query string `json:"query" jsonschema:"description=Exact text to search for in the transcription"`
}

func (tools *meetingTools) searchTranscription(
	ctx context.Context,
	params *searchTranscriptionParams,
) (string, error) {
	if strings.TrimSpace(params.Query) == "" {
		return "", fmt.Errorf("query is empty")
	}

	meeting, err := tools.getMeeting(ctx)

	if err != nil {
		return "", err
	}

	metadata, found := meeting.Attachments.Get(domain.AttachmentKindTranscription)

	if !found {
		return "meeting has no transcription yet", nil
	}

	download, err := tools.Objects.Download(ctx, &dto.ObjectDownloadParams{
		Key: metadata.Key,
	})

	if err != nil {
		return "", err
	}

	defer func() { _ = download.Body.Close() }()

	matches, err := tools.Search.Find(ctx, download.Body, params.Query)

	if err != nil {
		return "", err
	}

	if len(matches) == 0 {
		return "no matches found", nil
	}

	if len(matches) > maxSearchMatches {
		matches = matches[:maxSearchMatches]
	}

	var builder strings.Builder

	for _, match := range matches {
		fmt.Fprintf(&builder, "%d: %s\n", match.LineNumber, match.Snippet)
	}

	return builder.String(), nil
}

// getMeeting fetches the meeting the agent was asked about and verifies
// that it belongs to the user who started the chat, so the tools can never
// read data of someone else's meeting.
func (tools *meetingTools) getMeeting(ctx context.Context) (*domain.Meeting, error) {
	meetingID, err := MeetingIDFromContext(ctx)

	if err != nil {
		return nil, err
	}

	userID, err := UserIDFromContext(ctx)

	if err != nil {
		return nil, err
	}

	return tools.Meetings.GetForUser(ctx, meetingID, userID)
}

// attachment downloads the meeting's attachment of the given kind and
// returns its content as a string.
func (tools *meetingTools) attachment(
	ctx context.Context,
	kind domain.AttachmentKind,
) (string, error) {
	meeting, err := tools.getMeeting(ctx)

	if err != nil {
		return "", err
	}

	metadata, found := meeting.Attachments.Get(kind)

	if !found {
		return fmt.Sprintf("meeting has no %s attachment yet", kind), nil
	}

	download, err := tools.Objects.Download(ctx, &dto.ObjectDownloadParams{
		Key: metadata.Key,
	})

	if err != nil {
		return "", err
	}

	defer func() { _ = download.Body.Close() }()

	data, err := io.ReadAll(download.Body)

	if err != nil {
		return "", err
	}

	return string(data), nil
}

// truncate limits the tool output to limit runes so a large attachment
// does not overflow the model's context window.
func truncate(content string, limit int) string {
	runes := []rune(content)

	if len(runes) <= limit {
		return content
	}

	return string(runes[:limit]) + "\n... [truncated]"
}
