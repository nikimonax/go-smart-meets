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

// txHooks bundles the transactional mocks shared by the attachment
// processing usecase tests.
type txHooks struct {
	meetings *mock.MoqMeetingRepository
	uploads  *mock.MoqUploadRepository
}

func newUnitOfWorkWith(hooks *txHooks) *mock.MoqUnitOfWork {
	return &mock.MoqUnitOfWork{
		RunInTxFunc: func(
			_ context.Context,
			tr func(interfaces.Transactional) error,
		) error {
			return tr(interfaces.Transactional{
				Meetings: hooks.meetings,
				Uploads:  hooks.uploads,
			})
		},
	}
}

const transcriptText = "hello transcript"

// newMeetingWithAudio seeds a repository mock serving a single meeting
// with an audio attachment, and recording every save.
func newMeetingWithAudio() (*domain.Meeting, *txHooks) {
	meeting := domain.NewMeeting(domain.NewUserID())
	meeting.SetAudioMetadata(domain.ObjectMetadata{Key: "audio-key"})

	hooks := &txHooks{
		meetings: &mock.MoqMeetingRepository{},
		uploads:  &mock.MoqUploadRepository{},
	}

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

	hooks.meetings.SaveFunc = func(
		_ context.Context,
		_ *domain.Meeting,
	) error {
		return nil
	}

	hooks.uploads.AddFunc = func(
		_ context.Context,
		_ *domain.ObjectUpload,
	) error {
		return nil
	}

	hooks.uploads.GetFunc = func(
		_ context.Context,
		_ domain.UploadID,
	) (*domain.ObjectUpload, error) {
		return domain.NewObjectUpload("result-key"), nil
	}

	hooks.uploads.SaveFunc = func(
		_ context.Context,
		_ *domain.ObjectUpload,
	) error {
		return nil
	}

	return meeting, hooks
}

// capturedStorage wraps the storage mock and remembers the keys of
// the objects uploaded through it.
type capturedStorage struct {
	mock *mock.MoqObjectStorage

	uploadedKeys []domain.ObjectKey
}

// newObjectStorage mocks the storage serving the source attachment on
// download and capturing the uploaded result content.
func newObjectStorage(
	t *testing.T,
	sourceKey domain.ObjectKey,
	wantUploadContent string,
) *capturedStorage {
	t.Helper()

	captured := &capturedStorage{mock: &mock.MoqObjectStorage{}}

	captured.mock.DownloadFunc = func(
		_ context.Context,
		params *dto.ObjectDownloadParams,
	) (*dto.ObjectDownloadResult, error) {
		assert.Equal(t, sourceKey, params.Key)

		return &dto.ObjectDownloadResult{
			Body: io.NopCloser(strings.NewReader("source bytes")),
		}, nil
	}

	captured.mock.UploadFunc = func(
		_ context.Context,
		params *dto.ObjectUploadParams,
	) (*dto.ObjectUploadResult, error) {
		content, err := io.ReadAll(params.ContentStream)
		require.NoError(t, err)
		assert.Equal(t, wantUploadContent, string(content))

		captured.uploadedKeys = append(captured.uploadedKeys, params.Key)

		return &dto.ObjectUploadResult{Key: params.Key, SHA256: "deadbeef"}, nil
	}

	return captured
}

func TestTranscribeMeetingUseCase(t *testing.T) {
	t.Parallel()

	uploaderConfig := helper.UploaderConfig{MaxSize: 1 << 20}
	detector := object.NewMimetypeContentTypeDetector()

	t.Run("no audio attachment", func(t *testing.T) {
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

		usecase := NewTranscribeMeetingUseCase(
			testLogger(),
			newUnitOfWorkWith(hooks),
			&mock.MoqObjectStorage{},
			&mock.MoqTranscriptionClient{},
			detector,
			uploaderConfig,
		)

		err := usecase.Execute(t.Context(), dto.TranscribeMeeting{MeetingID: meeting.ID})

		require.ErrorIs(t, err, ErrNoAudio)
	})

	t.Run("meeting not found", func(t *testing.T) {
		t.Parallel()

		hooks := &txHooks{
			meetings: &mock.MoqMeetingRepository{},
			uploads:  &mock.MoqUploadRepository{},
		}
		hooks.meetings.GetFunc = func(
			_ context.Context,
			_ domain.MeetingID,
		) (*domain.Meeting, error) {
			return nil, interfaces.ErrNotFound
		}

		usecase := NewTranscribeMeetingUseCase(
			testLogger(),
			newUnitOfWorkWith(hooks),
			&mock.MoqObjectStorage{},
			&mock.MoqTranscriptionClient{},
			detector,
			uploaderConfig,
		)

		err := usecase.Execute(
			t.Context(),
			dto.TranscribeMeeting{MeetingID: domain.NewMeetingID()},
		)

		require.ErrorIs(t, err, interfaces.ErrNotFound)
	})

	t.Run("success attaches the transcription", func(t *testing.T) {
		t.Parallel()

		meeting, hooks := newMeetingWithAudio()

		transcriber := &mock.MoqTranscriptionClient{
			TranscribeFunc: func(
				_ context.Context,
				audio io.Reader,
			) (io.ReadCloser, error) {
				content, err := io.ReadAll(audio)
				require.NoError(t, err)
				assert.Equal(t, "source bytes", string(content))

				return io.NopCloser(strings.NewReader(transcriptText)), nil
			},
		}

		storage := newObjectStorage(t, "audio-key", transcriptText)

		usecase := NewTranscribeMeetingUseCase(
			testLogger(),
			newUnitOfWorkWith(hooks),
			storage.mock,
			transcriber,
			detector,
			uploaderConfig,
		)

		require.NoError(t, usecase.Execute(
			t.Context(),
			dto.TranscribeMeeting{MeetingID: meeting.ID},
		))

		require.Len(t, hooks.meetings.SaveCalls(), 2)

		final := hooks.meetings.SaveCalls()[1].Meeting

		require.NotNil(t, final.Attachments.Transcription)
		assert.Equal(t, storage.uploadedKeys[0], final.Attachments.Transcription.Key)
		assert.Equal(t, domain.MeetingProcessing, final.Status.State)
	})

	t.Run("transcription failure fails the usecase", func(t *testing.T) {
		t.Parallel()

		meeting, hooks := newMeetingWithAudio()

		transcribeErr := errors.New("whisper is down")

		transcriber := &mock.MoqTranscriptionClient{
			TranscribeFunc: func(
				_ context.Context,
				_ io.Reader,
			) (io.ReadCloser, error) {
				return nil, transcribeErr
			},
		}

		storage := newObjectStorage(t, "audio-key", "")

		usecase := NewTranscribeMeetingUseCase(
			testLogger(),
			newUnitOfWorkWith(hooks),
			storage.mock,
			transcriber,
			detector,
			uploaderConfig,
		)

		err := usecase.Execute(t.Context(), dto.TranscribeMeeting{MeetingID: meeting.ID})

		require.ErrorIs(t, err, transcribeErr)

		// only the initial "process started" save happened
		assert.Len(t, hooks.meetings.SaveCalls(), 1)
	})
}
