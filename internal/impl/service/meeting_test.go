package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase/helper"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	meetingv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/meeting/v1"
	"github.com/nikimonax/go-smart-meets/internal/testing/mock"
)

type meetingDeps struct {
	meetings   *mock.MoqMeetingRepository
	uploads    *mock.MoqUploadRepository
	uow        *mock.MoqUnitOfWork
	objects    *mock.MoqObjectStorage
	background *mock.MoqBackground
	search     *mock.MoqSearchStrategy
	agent      *mock.MoqMeetingAgentClient
	detector   *mock.MoqContentTypeDetector
	maxSize    int64

	// recorded by the default upload fixture
	uploadedParams *dto.ObjectUploadParams
	savedUploadRow *domain.ObjectUpload
}

func newMeetingDeps() *meetingDeps {
	deps := &meetingDeps{
		meetings:   &mock.MoqMeetingRepository{},
		uploads:    &mock.MoqUploadRepository{},
		uow:        &mock.MoqUnitOfWork{},
		objects:    &mock.MoqObjectStorage{},
		background: &mock.MoqBackground{},
		search:     &mock.MoqSearchStrategy{},
		agent:      &mock.MoqMeetingAgentClient{},
		maxSize:    1 << 20,
	}

	deps.uow.RunInTxFunc = func(_ context.Context, fn func(interfaces.Transactional) error) error {
		return fn(interfaces.Transactional{
			Uploads:    deps.uploads,
			Meetings:   deps.meetings,
			Background: deps.background,
		})
	}

	// the tests declare a well-known content type, so the detector can
	// pass the stream through without sniffing real audio signatures
	deps.detector = &mock.MoqContentTypeDetector{
		DetectFunc: func(reader io.Reader) (string, io.Reader, error) {
			data, err := io.ReadAll(reader)

			return "application/octet-stream", strings.NewReader(string(data)), err
		},
		MatchFunc: func(_, _ string) bool { return true },
	}

	var addedUpload *domain.ObjectUpload
	deps.uploads.AddFunc = func(_ context.Context, upload *domain.ObjectUpload) error {
		clone := *upload
		addedUpload = &clone
		return nil
	}
	deps.uploads.GetFunc = func(
		_ context.Context,
		id domain.UploadID,
	) (*domain.ObjectUpload, error) {
		if addedUpload == nil || addedUpload.ID != id {
			return nil, interfaces.ErrNotFound
		}

		clone := *addedUpload

		return &clone, nil
	}
	deps.uploads.SaveFunc = func(_ context.Context, upload *domain.ObjectUpload) error {
		clone := *upload
		deps.savedUploadRow = &clone
		return nil
	}

	deps.objects.UploadFunc = func(
		_ context.Context,
		params *dto.ObjectUploadParams,
	) (*dto.ObjectUploadResult, error) {
		data, err := io.ReadAll(params.ContentStream)

		if err != nil {
			return nil, err
		}

		deps.uploadedParams = &dto.ObjectUploadParams{
			Key:         params.Key,
			ContentType: params.ContentType,
		}

		sum := sha256.Sum256(data)

		return &dto.ObjectUploadResult{
			Key:    params.Key,
			Size:   int64(len(data)),
			SHA256: hex.EncodeToString(sum[:]),
		}, nil
	}

	return deps
}

func (deps *meetingDeps) service() *MeetingService {
	return NewMeetingService(
		usecase.NewCreateMeetingUseCase(
			testLogger(),
			deps.uow,
			deps.objects,
			deps.detector,
			helper.UploaderConfig{MaxSize: deps.maxSize},
		),
		usecase.NewGetMeetingStatusUseCase(testLogger(), deps.meetings),
		usecase.NewRetryMeetingUseCase(testLogger(), deps.uow),
		usecase.NewDeleteMeetingUseCase(testLogger(), deps.uow, deps.objects),
		usecase.NewListMeetingsUseCase(testLogger(), deps.meetings),
		usecase.NewGetMeetingAttachmentUseCase(testLogger(), deps.meetings, deps.objects),
		usecase.NewFindMeetingAttachmentUseCase(
			testLogger(),
			deps.meetings,
			deps.objects,
			deps.search,
		),
		usecase.NewChatMeetingUseCase(testLogger(), deps.meetings, deps.agent),
	)
}

func TestMeetingServiceGetMeetingStatus(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	meeting := domain.NewMeeting(user)
	meeting.Status = domain.MeetingStatus{
		State:     domain.MeetingFailed,
		Step:      domain.MeetingProcessNoStep,
		Attempt:   3,
		LastError: "whisper exploded",
	}

	deps := newMeetingDeps()

	var seenUser domain.UserID
	deps.meetings.GetForUserFunc = func(
		_ context.Context,
		id domain.MeetingID,
		userID domain.UserID,
	) (*domain.Meeting, error) {
		seenUser = userID

		if id != meeting.ID {
			return nil, interfaces.ErrNotFound
		}

		clone := *meeting

		return &clone, nil
	}

	t.Run("maps the meeting status", func(t *testing.T) {
		res, err := deps.service().
			GetMeetingStatus(authCtx(user), meetingv1.GetMeetingStatusRequest_builder{
				MeetingId: meeting.ID.String(),
			}.Build())

		require.NoError(t, err)
		assert.Equal(t, user, seenUser)
		assert.Equal(t, "failed", res.GetState())
		assert.Empty(t, res.GetStep())
		assert.Equal(t, int32(3), res.GetAttempt())
		assert.Equal(t, "whisper exploded", res.GetLastError())
	})

	t.Run("invalid meeting id is invalid argument", func(t *testing.T) {
		_, err := deps.service().
			GetMeetingStatus(authCtx(user), meetingv1.GetMeetingStatusRequest_builder{
				MeetingId: "not-a-uuid",
			}.Build())

		requireStatus(t, err, codes.InvalidArgument)
	})

	t.Run("alien meeting is not found", func(t *testing.T) {
		_, err := deps.service().
			GetMeetingStatus(authCtx(user), meetingv1.GetMeetingStatusRequest_builder{
				MeetingId: domain.NewMeetingID().String(),
			}.Build())

		requireStatus(t, err, codes.NotFound)
	})

	t.Run("anonymous request is unauthenticated", func(t *testing.T) {
		_, err := deps.service().GetMeetingStatus(
			context.Background(),
			meetingv1.GetMeetingStatusRequest_builder{
				MeetingId: meeting.ID.String(),
			}.Build(),
		)

		requireStatus(t, err, codes.Unauthenticated)
	})
}

func TestMeetingServiceRetryMeeting(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()

	t.Run("reschedules a failed meeting", func(t *testing.T) {
		deps := newMeetingDeps()

		meeting := domain.NewMeeting(user)
		meeting.FailProcess(errors.New("transcription failed"), true)

		var saved *domain.Meeting
		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			clone := *meeting

			return &clone, nil
		}
		deps.meetings.SaveFunc = func(_ context.Context, meeting *domain.Meeting) error {
			clone := *meeting
			saved = &clone
			return nil
		}

		var submitted []domain.MeetingID
		deps.background.SubmitMeetingProcessFunc = func(_ context.Context, id domain.MeetingID) error {
			submitted = append(submitted, id)
			return nil
		}

		_, err := deps.service().RetryMeeting(authCtx(user), meetingv1.RetryMeetingRequest_builder{
			MeetingId: meeting.ID.String(),
		}.Build())

		require.NoError(t, err)
		require.NotNil(t, saved)
		assert.Equal(t, domain.MeetingCreated, saved.Status.State)
		assert.Equal(t, []domain.MeetingID{meeting.ID}, submitted)
	})

	t.Run("healthy meeting is failed precondition", func(t *testing.T) {
		deps := newMeetingDeps()

		meeting := domain.NewMeeting(user)
		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			clone := *meeting

			return &clone, nil
		}

		_, err := deps.service().RetryMeeting(authCtx(user), meetingv1.RetryMeetingRequest_builder{
			MeetingId: meeting.ID.String(),
		}.Build())

		requireStatus(t, err, codes.FailedPrecondition)
	})

	t.Run("invalid meeting id is invalid argument", func(t *testing.T) {
		_, err := newMeetingDeps().service().
			RetryMeeting(authCtx(user), meetingv1.RetryMeetingRequest_builder{
				MeetingId: "not-a-uuid",
			}.Build())

		requireStatus(t, err, codes.InvalidArgument)
	})
}

func TestMeetingServiceDeleteMeeting(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	meeting := domain.NewMeeting(user)
	meeting.SetAudioMetadata(domain.ObjectMetadata{Key: "audio-key"})
	meeting.SetSummaryMetadata(domain.ObjectMetadata{Key: "summary-key"})

	t.Run("deletes the meeting and purges its objects", func(t *testing.T) {
		deps := newMeetingDeps()

		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			clone := *meeting

			return &clone, nil
		}

		var deleted []domain.ObjectKey
		deps.objects.DeleteFunc = func(_ context.Context, key domain.ObjectKey) error {
			deleted = append(deleted, key)
			return nil
		}

		var removed domain.MeetingID
		deps.meetings.DeleteFunc = func(_ context.Context, id domain.MeetingID) error {
			removed = id
			return nil
		}

		_, err := deps.service().
			DeleteMeeting(authCtx(user), meetingv1.DeleteMeetingRequest_builder{
				MeetingId: meeting.ID.String(),
			}.Build())

		require.NoError(t, err)
		assert.Equal(t, meeting.ID, removed)
		assert.ElementsMatch(t, []domain.ObjectKey{"audio-key", "summary-key"}, deleted)
	})

	t.Run("invalid meeting id is invalid argument", func(t *testing.T) {
		_, err := newMeetingDeps().service().
			DeleteMeeting(authCtx(user), meetingv1.DeleteMeetingRequest_builder{
				MeetingId: "not-a-uuid",
			}.Build())

		requireStatus(t, err, codes.InvalidArgument)
	})

	t.Run("alien meeting is not found", func(t *testing.T) {
		deps := newMeetingDeps()
		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			return nil, interfaces.ErrNotFound
		}

		_, err := deps.service().
			DeleteMeeting(authCtx(user), meetingv1.DeleteMeetingRequest_builder{
				MeetingId: domain.NewMeetingID().String(),
			}.Build())

		requireStatus(t, err, codes.NotFound)
	})

	t.Run("processing meeting is failed precondition", func(t *testing.T) {
		deps := newMeetingDeps()

		processing := domain.NewMeeting(user)
		processing.StartProcess(domain.MeetingProcessTranscribeStep)

		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			clone := *processing

			return &clone, nil
		}

		_, err := deps.service().
			DeleteMeeting(authCtx(user), meetingv1.DeleteMeetingRequest_builder{
				MeetingId: processing.ID.String(),
			}.Build())

		requireStatus(t, err, codes.FailedPrecondition)
	})
}

func TestMeetingServiceListMeetings(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	createdAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	deps := newMeetingDeps()
	deps.meetings.ListFunc = func(
		_ context.Context,
		userID domain.UserID,
	) ([]*domain.MeetingInfo, error) {
		require.Equal(t, user, userID)

		return []*domain.MeetingInfo{
			{ID: domain.NewMeetingID(), Name: "First", CreatedBy: user, CreatedAt: createdAt},
			{ID: domain.NewMeetingID(), Name: "Second", CreatedBy: user, CreatedAt: createdAt},
		}, nil
	}

	res, err := deps.service().ListMeetings(
		authCtx(user),
		meetingv1.ListMeetingsRequest_builder{}.Build(),
	)

	require.NoError(t, err)
	require.Len(t, res.GetMeetings(), 2)

	assert.Equal(t, "First", res.GetMeetings()[0].GetName())
	assert.Equal(t, user.String(), res.GetMeetings()[0].GetCreatedBy())
	assert.True(t, res.GetMeetings()[0].GetCreatedAt().AsTime().Equal(createdAt))

	t.Run("anonymous request is unauthenticated", func(t *testing.T) {
		_, err := deps.service().ListMeetings(
			context.Background(),
			meetingv1.ListMeetingsRequest_builder{}.Build(),
		)

		requireStatus(t, err, codes.Unauthenticated)
	})
}

func TestMeetingServiceChat(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	meeting := domain.NewMeeting(user)

	newDeps := func() *meetingDeps {
		deps := newMeetingDeps()
		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			clone := *meeting

			return &clone, nil
		}

		return deps
	}

	t.Run("returns the agent answer", func(t *testing.T) {
		deps := newDeps()

		var lastQuestion string
		deps.agent.ChatFunc = func(
			_ context.Context,
			_ domain.UserID,
			_ domain.MeetingID,
			question string,
		) (string, error) {
			lastQuestion = question

			return "the answer", nil
		}

		res, err := deps.service().Chat(authCtx(user), meetingv1.ChatRequest_builder{
			MeetingId: meeting.ID.String(),
			Question:  "what was discussed?",
		}.Build())

		require.NoError(t, err)
		assert.Equal(t, "the answer", res.GetAnswer())
		assert.Equal(t, "what was discussed?", lastQuestion)
	})

	t.Run("empty question is invalid argument", func(t *testing.T) {
		_, err := newDeps().service().Chat(authCtx(user), meetingv1.ChatRequest_builder{
			MeetingId: meeting.ID.String(),
			Question:  "   ",
		}.Build())

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Equal(t, usecase.ErrEmptyQuestion.Error(), message)
	})

	t.Run("alien meeting is not found", func(t *testing.T) {
		deps := newDeps()
		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			return nil, interfaces.ErrNotFound
		}

		_, err := deps.service().Chat(authCtx(user), meetingv1.ChatRequest_builder{
			MeetingId: meeting.ID.String(),
			Question:  "what was discussed?",
		}.Build())

		requireStatus(t, err, codes.NotFound)
	})

	t.Run("invalid meeting id is invalid argument", func(t *testing.T) {
		_, err := newDeps().service().Chat(authCtx(user), meetingv1.ChatRequest_builder{
			MeetingId: "not-a-uuid",
			Question:  "what was discussed?",
		}.Build())

		requireStatus(t, err, codes.InvalidArgument)
	})
}

func TestMeetingServiceFindMeetingAttachment(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	meeting := domain.NewMeeting(user)
	meeting.SetTranscriptionMetadata(domain.ObjectMetadata{Key: "transcript-key"})

	newDeps := func() *meetingDeps {
		deps := newMeetingDeps()
		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			clone := *meeting

			return &clone, nil
		}
		deps.objects.DownloadFunc = func(
			_ context.Context,
			params *dto.ObjectDownloadParams,
		) (*dto.ObjectDownloadResult, error) {
			assert.Equal(t, "transcript-key", params.Key)

			return &dto.ObjectDownloadResult{
				Body: io.NopCloser(strings.NewReader("line one\nline two")),
			}, nil
		}

		return deps
	}

	t.Run("streams the matches", func(t *testing.T) {
		deps := newDeps()

		var lastQuery string
		deps.search.FindFunc = func(_ context.Context, _ io.Reader, query string) ([]dto.Match, error) {
			lastQuery = query

			return []dto.Match{{
				LineNumber: 2,
				Snippet:    "line two",
				Score:      0.5,
				Spans:      []dto.Span{{Start: 0, End: 4}},
			}}, nil
		}

		stream := &fakeServerStream[meetingv1.FindMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := deps.service().FindMeetingAttachment(meetingv1.FindMeetingAttachmentRequest_builder{
			MeetingId: meeting.ID.String(),
			Kind:      string(domain.AttachmentKindTranscription),
			Query:     "line",
		}.Build(), stream)

		require.NoError(t, err)
		assert.Equal(t, "line", lastQuery)
		require.Len(t, stream.sent, 1)

		match := stream.sent[0].GetMatch()
		assert.Equal(t, int32(2), match.GetLineNumber())
		assert.Equal(t, "line two", match.GetSnippet())
		assert.InDelta(t, 0.5, match.GetScore(), 0.0001)
		require.Len(t, match.GetSpans(), 1)
		assert.Equal(t, int32(0), match.GetSpans()[0].GetStart())
		assert.Equal(t, int32(4), match.GetSpans()[0].GetEnd())
	})

	t.Run("empty query is invalid argument", func(t *testing.T) {
		stream := &fakeServerStream[meetingv1.FindMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := newDeps().service().
			FindMeetingAttachment(meetingv1.FindMeetingAttachmentRequest_builder{
				MeetingId: meeting.ID.String(),
				Kind:      string(domain.AttachmentKindTranscription),
			}.Build(), stream)

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Equal(t, "query is empty", message)
		assert.Empty(t, stream.sent)
	})

	t.Run("audio kind is invalid argument", func(t *testing.T) {
		stream := &fakeServerStream[meetingv1.FindMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := newDeps().service().
			FindMeetingAttachment(meetingv1.FindMeetingAttachmentRequest_builder{
				MeetingId: meeting.ID.String(),
				Kind:      string(domain.AttachmentKindAudio),
				Query:     "line",
			}.Build(), stream)

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Contains(t, message, "invalid file kind")
	})

	t.Run("no attachment is failed precondition", func(t *testing.T) {
		deps := newMeetingDeps()
		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			clone := *domain.NewMeeting(user)

			return &clone, nil
		}

		stream := &fakeServerStream[meetingv1.FindMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := deps.service().FindMeetingAttachment(meetingv1.FindMeetingAttachmentRequest_builder{
			MeetingId: meeting.ID.String(),
			Kind:      string(domain.AttachmentKindSummary),
			Query:     "line",
		}.Build(), stream)

		message := requireStatus(t, err, codes.NotFound)
		assert.Contains(t, message, usecase.ErrNoAttachment.Error())
	})

	t.Run("invalid meeting id is invalid argument", func(t *testing.T) {
		stream := &fakeServerStream[meetingv1.FindMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := newDeps().service().
			FindMeetingAttachment(meetingv1.FindMeetingAttachmentRequest_builder{
				MeetingId: "not-a-uuid",
				Kind:      string(domain.AttachmentKindTranscription),
				Query:     "line",
			}.Build(), stream)

		requireStatus(t, err, codes.InvalidArgument)
	})
}

func TestMeetingServiceGetMeetingAttachment(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	meeting := domain.NewMeeting(user)
	content := []byte("transcription text")
	meeting.SetTranscriptionMetadata(domain.ObjectMetadata{
		Key:         "transcript-key",
		ContentType: "text/plain",
		Size:        int64(len(content)),
		SHA256:      "deadbeef",
	})

	newDeps := func() *meetingDeps {
		deps := newMeetingDeps()
		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			clone := *meeting

			return &clone, nil
		}

		return deps
	}

	t.Run("streams metadata and content", func(t *testing.T) {
		deps := newDeps()

		var requestedKey domain.ObjectKey
		deps.objects.DownloadFunc = func(
			_ context.Context,
			params *dto.ObjectDownloadParams,
		) (*dto.ObjectDownloadResult, error) {
			requestedKey = params.Key

			return &dto.ObjectDownloadResult{
				Body: io.NopCloser(strings.NewReader(string(content))),
			}, nil
		}

		stream := &fakeServerStream[meetingv1.GetMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := deps.service().GetMeetingAttachment(meetingv1.GetMeetingAttachmentRequest_builder{
			MeetingId: meeting.ID.String(),
			Kind:      string(domain.AttachmentKindTranscription),
		}.Build(), stream)

		require.NoError(t, err)
		assert.Equal(t, "transcript-key", requestedKey)

		require.Len(t, stream.sent, 2)

		assert.True(t, stream.sent[0].HasMetadata())

		metadata := stream.sent[0].GetMetadata()
		assert.Equal(t, "text/plain", metadata.GetMimeType())
		assert.Equal(t, "deadbeef", metadata.GetChecksumSha256())
		assert.Equal(t, content, stream.sent[1].GetChunk())
	})

	t.Run("no attachment is failed precondition", func(t *testing.T) {
		deps := newMeetingDeps()
		deps.meetings.GetForUserFunc = func(context.Context, domain.MeetingID, domain.UserID) (*domain.Meeting, error) {
			clone := *domain.NewMeeting(user)

			return &clone, nil
		}

		stream := &fakeServerStream[meetingv1.GetMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := deps.service().GetMeetingAttachment(meetingv1.GetMeetingAttachmentRequest_builder{
			MeetingId: meeting.ID.String(),
			Kind:      string(domain.AttachmentKindSummary),
		}.Build(), stream)

		message := requireStatus(t, err, codes.NotFound)
		assert.Contains(t, message, usecase.ErrNoAttachment.Error())
		assert.Empty(t, stream.sent)
	})

	t.Run("missing object is not found", func(t *testing.T) {
		deps := newDeps()
		deps.objects.DownloadFunc = func(
			context.Context,
			*dto.ObjectDownloadParams,
		) (*dto.ObjectDownloadResult, error) {
			return nil, interfaces.ErrNotFound
		}

		stream := &fakeServerStream[meetingv1.GetMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := deps.service().GetMeetingAttachment(meetingv1.GetMeetingAttachmentRequest_builder{
			MeetingId: meeting.ID.String(),
			Kind:      string(domain.AttachmentKindTranscription),
		}.Build(), stream)

		requireStatus(t, err, codes.NotFound)
	})

	t.Run("invalid meeting id is invalid argument", func(t *testing.T) {
		stream := &fakeServerStream[meetingv1.GetMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := newDeps().service().
			GetMeetingAttachment(meetingv1.GetMeetingAttachmentRequest_builder{
				MeetingId: "not-a-uuid",
				Kind:      string(domain.AttachmentKindTranscription),
			}.Build(), stream)

		requireStatus(t, err, codes.InvalidArgument)
	})

	t.Run("audio kind is invalid argument", func(t *testing.T) {
		stream := &fakeServerStream[meetingv1.GetMeetingAttachmentResponse]{ctx: authCtx(user)}

		err := newDeps().service().
			GetMeetingAttachment(meetingv1.GetMeetingAttachmentRequest_builder{
				MeetingId: meeting.ID.String(),
				Kind:      string(domain.AttachmentKindAudio),
			}.Build(), stream)

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Contains(t, message, "invalid file kind")
	})
}

func TestMeetingServiceUploadAudio(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	content := []byte("fake audio payload")

	newUploadStream := func(
		ctx context.Context,
		reqs ...*meetingv1.UploadAudioRequest,
	) *fakeClientStream[meetingv1.UploadAudioRequest, meetingv1.UploadAudioResponse] {
		return &fakeClientStream[
			meetingv1.UploadAudioRequest, meetingv1.UploadAudioResponse,
		]{ctx: ctx, reqs: reqs}
	}

	metadata := func(checksum string) *meetingv1.UploadAudioRequest {
		file := meetingv1.FileMetadata_builder{
			MimeType: "audio/mpeg",
		}.Build()

		if checksum != "" {
			file.SetChecksumSha256(checksum)
		}

		return meetingv1.UploadAudioRequest_builder{Metadata: file}.Build()
	}

	chunk := func(data []byte) *meetingv1.UploadAudioRequest {
		return meetingv1.UploadAudioRequest_builder{Chunk: data}.Build()
	}

	t.Run("creates the meeting from the streamed audio", func(t *testing.T) {
		deps := newMeetingDeps()

		var addedMeeting *domain.Meeting
		deps.meetings.AddFunc = func(_ context.Context, meeting *domain.Meeting) error {
			clone := *meeting
			addedMeeting = &clone
			return nil
		}

		var submitted []domain.MeetingID
		deps.background.SubmitMeetingProcessFunc = func(_ context.Context, id domain.MeetingID) error {
			submitted = append(submitted, id)
			return nil
		}

		sum := sha256.Sum256(content)

		stream := newUploadStream(
			authCtx(user),
			metadata(hex.EncodeToString(sum[:])),
			chunk(content),
		)

		err := deps.service().UploadAudio(stream)

		require.NoError(t, err)
		require.Len(t, stream.responses, 1)

		require.NotNil(t, addedMeeting)
		assert.Equal(t, addedMeeting.ID.String(), stream.responses[0].GetMeetingId())
		assert.Equal(t, user, addedMeeting.CreatedBy)

		require.NotNil(t, addedMeeting.Attachments.Audio)
		assert.Equal(t, "audio/mpeg", addedMeeting.Attachments.Audio.ContentType)
		assert.Equal(t, hex.EncodeToString(sum[:]), addedMeeting.Attachments.Audio.SHA256)

		require.NotNil(t, deps.uploadedParams)
		assert.Equal(t, "audio/mpeg", deps.uploadedParams.ContentType)

		require.NotNil(t, deps.savedUploadRow)
		assert.Equal(t, domain.UploadCompleted, deps.savedUploadRow.Status)

		assert.Equal(t, []domain.MeetingID{addedMeeting.ID}, submitted)
	})

	t.Run("declared checksum mismatch is invalid argument", func(t *testing.T) {
		deps := newMeetingDeps()

		wrong := strings.Repeat("0", sha256.Size*2-1) + "1"

		err := deps.service().UploadAudio(newUploadStream(
			authCtx(user),
			metadata(wrong),
			chunk(content),
		))

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Contains(t, message, "checksum mismatch")
	})

	t.Run("malformed checksum is invalid argument", func(t *testing.T) {
		err := newMeetingDeps().service().UploadAudio(newUploadStream(
			authCtx(user),
			metadata("not-hex"),
			chunk(content),
		))

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Contains(t, message, "checksum_sha256")
	})

	t.Run("unsupported content type is invalid argument", func(t *testing.T) {
		deps := newMeetingDeps()

		stream := newUploadStream(authCtx(user))
		stream.reqs = append(stream.reqs, meetingv1.UploadAudioRequest_builder{
			Metadata: meetingv1.FileMetadata_builder{MimeType: "text/plain"}.Build(),
		}.Build())

		err := deps.service().UploadAudio(stream)

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Contains(t, message, "unsupported audio content type")
	})

	t.Run("upload beyond the size limit is resource exhausted", func(t *testing.T) {
		deps := newMeetingDeps()
		deps.maxSize = 4

		err := deps.service().UploadAudio(newUploadStream(
			authCtx(user),
			metadata(""),
			chunk(content),
		))

		requireStatus(t, err, codes.ResourceExhausted)
	})

	t.Run("missing user is unauthenticated", func(t *testing.T) {
		err := newMeetingDeps().service().UploadAudio(newUploadStream(
			context.Background(),
			metadata(""),
			chunk(content),
		))

		requireStatus(t, err, codes.Unauthenticated)
	})

	t.Run("first message must carry the metadata", func(t *testing.T) {
		err := newMeetingDeps().service().UploadAudio(newUploadStream(
			authCtx(user),
			chunk(content),
		))

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Equal(t, "first message must contain file metadata", message)
	})

	t.Run("empty stream is invalid argument", func(t *testing.T) {
		err := newMeetingDeps().service().UploadAudio(newUploadStream(authCtx(user)))

		message := requireStatus(t, err, codes.InvalidArgument)
		assert.Equal(t, "stream closed before metadata was sent", message)
	})
}
