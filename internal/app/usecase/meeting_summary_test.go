package usecase

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/testing/mock"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase/helper"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/object"
)

const summaryJSON = `{
	"title": "Budget Planning",
	"summary": "The team agreed on the budget.",
	"topics": ["budget"],
	"decisions": [{"decision": "approve", "context": "under spend limit"}]
}`

func TestSummaryMeetingUseCase(t *testing.T) {
	t.Parallel()

	uploaderConfig := helper.UploaderConfig{MaxSize: 1 << 20}
	detector := object.NewMimetypeContentTypeDetector()

	newUseCase := func(
		t *testing.T,
		hooks *txHooks,
		summary interfaces.SummaryClient,
	) (*SummaryMeetingUseCase, *capturedStorage) {
		t.Helper()

		storage := newObjectStorage(t, "transcript-key", summaryJSON)

		usecase := NewSummaryMeetingUseCase(
			testLogger(),
			newUnitOfWorkWith(hooks),
			storage.mock,
			summary,
			detector,
			uploaderConfig,
		)

		return usecase, storage
	}

	t.Run("no transcription attachment", func(t *testing.T) {
		t.Parallel()

		meeting := domain.NewMeeting(domain.NewUserID())

		hooks := &txHooks{
			meetings: &mock.MoqMeetingRepository{},
			uploads:  &mock.MoqUploadRepository{},
		}
		hooks.meetings.GetFunc = func(
			_ context.Context,
			_ domain.MeetingID,
		) (*domain.Meeting, error) {
			clone := *meeting

			return &clone, nil
		}
		hooks.meetings.SaveFunc = func(
			_ context.Context,
			_ *domain.Meeting,
		) error {
			return nil
		}

		usecase, _ := newUseCase(t, hooks, &mock.MoqSummaryClient{})

		err := usecase.Execute(t.Context(), dto.SummaryMeeting{MeetingID: meeting.ID})

		require.ErrorIs(t, err, ErrNoTranscription)
	})

	t.Run("success renames the meeting and attaches the summary", func(t *testing.T) {
		t.Parallel()

		meeting, hooks := newMeetingWithAudio()
		meeting.SetTranscriptionMetadata(domain.ObjectMetadata{Key: "transcript-key"})

		summarizer := &mock.MoqSummaryClient{
			SummaryFunc: func(
				_ context.Context,
				text io.Reader,
			) (io.ReadCloser, error) {
				content, err := io.ReadAll(text)
				require.NoError(t, err)
				assert.Equal(t, "source bytes", string(content))

				return io.NopCloser(strings.NewReader(summaryJSON)), nil
			},
		}

		// the summary usecase downloads the transcription, not the audio
		hooks.meetings.GetFunc = func(
			_ context.Context,
			id domain.MeetingID,
		) (*domain.Meeting, error) {
			if id != meeting.ID {
				return nil, interfaces.ErrNotFound
			}

			clone := *meeting

			return &clone, nil
		}

		usecase, storage := newUseCase(t, hooks, summarizer)

		require.NoError(t, usecase.Execute(
			t.Context(),
			dto.SummaryMeeting{MeetingID: meeting.ID},
		))

		require.Len(t, hooks.meetings.SaveCalls(), 2)

		final := hooks.meetings.SaveCalls()[1].Meeting

		assert.Equal(t, "Budget Planning", final.Name)

		require.NotNil(t, final.Attachments.Summary)
		assert.Equal(t, storage.uploadedKeys[0], final.Attachments.Summary.Key)
		assert.Equal(t, domain.MeetingProcessing, final.Status.State)
	})

	t.Run("invalid summary JSON fails the usecase", func(t *testing.T) {
		t.Parallel()

		meeting, hooks := newMeetingWithAudio()
		meeting.SetTranscriptionMetadata(domain.ObjectMetadata{Key: "transcript-key"})

		summarizer := &mock.MoqSummaryClient{
			SummaryFunc: func(
				_ context.Context,
				_ io.Reader,
			) (io.ReadCloser, error) {
				return io.NopCloser(strings.NewReader("not json at all")), nil
			},
		}

		usecase, _ := newUseCase(t, hooks, summarizer)

		err := usecase.Execute(t.Context(), dto.SummaryMeeting{MeetingID: meeting.ID})

		require.ErrorContains(t, err, "parse meeting summary")

		// the invalid result must not be attached to the meeting
		assert.Len(t, hooks.meetings.SaveCalls(), 1)
	})

	t.Run("summarization failure fails the usecase", func(t *testing.T) {
		t.Parallel()

		meeting, hooks := newMeetingWithAudio()
		meeting.SetTranscriptionMetadata(domain.ObjectMetadata{Key: "transcript-key"})

		summaryErr := errors.New("llm is down")

		summarizer := &mock.MoqSummaryClient{
			SummaryFunc: func(
				_ context.Context,
				_ io.Reader,
			) (io.ReadCloser, error) {
				return nil, summaryErr
			},
		}

		usecase, _ := newUseCase(t, hooks, summarizer)

		err := usecase.Execute(t.Context(), dto.SummaryMeeting{MeetingID: meeting.ID})

		require.ErrorIs(t, err, summaryErr)
		assert.Len(t, hooks.meetings.SaveCalls(), 1)
	})
}
