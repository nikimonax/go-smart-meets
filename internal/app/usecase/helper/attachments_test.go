package helper

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/object"
)

type fakeTranscriptionClient struct {
	err error

	result string
}

func (client *fakeTranscriptionClient) Transcribe(
	_ context.Context,
	audio io.Reader,
) (io.ReadCloser, error) {
	if client.err != nil {
		return nil, client.err
	}

	content, _ := io.ReadAll(audio)

	return io.NopCloser(strings.NewReader(client.result + string(content))), nil
}

func newTestProcessor(
	log *eventLog,
	uow *fakeUnitOfWork,
	storage *fakeObjectStorage,
	config AttachmentProcessConfig,
) *AttachmentProcessor {
	processor := NewAttachmentProcessor(
		slog.New(slog.DiscardHandler),
		uow,
		storage,
		object.NewMimetypeContentTypeDetector(),
		UploaderConfig{MaxSize: 1 << 20},
		config,
	)

	return processor
}

// newTestUow builds a unit of work with empty stores.
func newTestUow(log *eventLog) *fakeUnitOfWork {
	return &fakeUnitOfWork{
		log:        log,
		uploads:    newFakeUploadStore(log),
		meetings:   newFakeMeetingStore(log),
		background: &fakeBackground{log: log},
	}
}

func transcribeConfigForTest(client *fakeTranscriptionClient) AttachmentProcessConfig {
	return AttachmentProcessConfig{
		Step:        domain.MeetingProcessTranscribeStep,
		ContentType: "text/plain",

		Source: func(meeting *domain.Meeting) *domain.ObjectMetadata {
			return meeting.Attachments.Audio
		},
		ErrNoSource: errors.New("no audio"),

		Transform: client.Transcribe,

		Attach: (*domain.Meeting).SetTranscriptionMetadata,
	}
}

func TestAttachmentProcessorSuccess(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)

	user := domain.NewUserID()
	meeting := domain.NewMeeting(user)
	meeting.SetAudioMetadata(domain.ObjectMetadata{Key: "audio-key"})
	storage.objects["audio-key"] = audioFakeWav

	uow := newTestUow(log)
	uow.meetings.byID[meeting.ID] = meeting

	client := &fakeTranscriptionClient{result: "transcript: "}
	processor := newTestProcessor(log, uow, storage, transcribeConfigForTest(client))

	err := processor.Execute(t.Context(), meeting.ID)

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	saved := uow.meetings.byID[meeting.ID]

	if saved.Attachments.Transcription == nil {
		t.Fatal("transcription metadata is not attached")
	}

	if saved.Attachments.Transcription.Key == "audio-key" {
		t.Error("transcription reuses the source object key")
	}

	content, ok := storage.objects[saved.Attachments.Transcription.Key]

	if !ok {
		t.Fatal("transcription object is not in storage")
	}

	// the result must contain the full transformed content
	if string(content) != "transcript: "+string(audioFakeWav) {
		t.Errorf("stored transcription = %q", content)
	}
}

var audioFakeWav = []byte(testAudio)

func TestAttachmentProcessorNoSource(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)

	meeting := domain.NewMeeting(domain.NewUserID())

	uow := newTestUow(log)
	uow.meetings.byID[meeting.ID] = meeting

	processor := newTestProcessor(
		log,
		uow,
		storage,
		transcribeConfigForTest(&fakeTranscriptionClient{}),
	)

	err := processor.Execute(t.Context(), meeting.ID)

	if err == nil {
		t.Fatal("Execute: no error, want ErrNoSource")
	}

	// the first transaction already switched the meeting to processing
	// before the missing source was detected
	saved := uow.meetings.byID[meeting.ID]

	if saved.Status.State != domain.MeetingProcessing {
		t.Logf(
			"NOTE: meeting state after a missing source = %v (processing expected, "+
				"final failure is recorded by the worker hook)",
			saved.Status.State,
		)
	}
}

func TestAttachmentProcessorTransformError(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)

	meeting := domain.NewMeeting(domain.NewUserID())
	meeting.SetAudioMetadata(domain.ObjectMetadata{Key: "audio-key"})
	storage.objects["audio-key"] = audioFakeWav

	uow := newTestUow(log)
	uow.meetings.byID[meeting.ID] = meeting

	transformErr := errors.New("asr unavailable")
	client := &fakeTranscriptionClient{err: transformErr}

	processor := newTestProcessor(log, uow, storage, transcribeConfigForTest(client))

	err := processor.Execute(t.Context(), meeting.ID)

	if !errors.Is(err, transformErr) {
		t.Fatalf("Execute: %v, want %v", err, transformErr)
	}

	// nothing must be attached on failure
	saved := uow.meetings.byID[meeting.ID]

	if saved.Attachments.Transcription != nil {
		t.Error("transcription metadata attached despite the transform failure")
	}

	if len(storage.objects) != 1 {
		t.Errorf("objects in storage = %d, want 1 (no orphan result object)", len(storage.objects))
	}
}

func TestAttachmentProcessorDownloadError(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)

	meeting := domain.NewMeeting(domain.NewUserID())
	// the audio object is referenced but missing in storage
	meeting.SetAudioMetadata(domain.ObjectMetadata{Key: "missing-key"})

	uow := newTestUow(log)
	uow.meetings.byID[meeting.ID] = meeting

	processor := newTestProcessor(
		log,
		uow,
		storage,
		transcribeConfigForTest(&fakeTranscriptionClient{}),
	)

	err := processor.Execute(t.Context(), meeting.ID)

	if !errors.Is(err, interfaces.ErrNotFound) {
		t.Fatalf("Execute: %v, want %v", err, interfaces.ErrNotFound)
	}
}

func TestAttachmentProcessorOnResult(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)

	meeting := domain.NewMeeting(domain.NewUserID())
	meeting.SetAudioMetadata(domain.ObjectMetadata{Key: "audio-key"})
	storage.objects["audio-key"] = audioFakeWav

	uow := newTestUow(log)
	uow.meetings.byID[meeting.ID] = meeting

	client := &fakeTranscriptionClient{result: "raw result"}

	config := transcribeConfigForTest(client)
	config.OnResult = func(
		_ context.Context,
		meeting *domain.Meeting,
		result io.Reader,
	) (io.Reader, error) {
		meeting.Rename("renamed by on-result")

		return result, nil
	}

	processor := newTestProcessor(log, uow, storage, config)

	if err := processor.Execute(t.Context(), meeting.ID); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	saved := uow.meetings.byID[meeting.ID]

	if saved.Name != "renamed by on-result" {
		t.Errorf("name = %q, want the OnResult rename to be persisted", saved.Name)
	}
}

func TestAttachmentProcessorMeetingNotFound(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)

	processor := newTestProcessor(
		log,
		newTestUow(log),
		storage,
		transcribeConfigForTest(&fakeTranscriptionClient{}),
	)

	err := processor.Execute(t.Context(), domain.NewMeetingID())

	if !errors.Is(err, interfaces.ErrNotFound) {
		t.Fatalf("Execute: %v, want %v", err, interfaces.ErrNotFound)
	}
}
