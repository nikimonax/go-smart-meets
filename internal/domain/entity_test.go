package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNewUser(t *testing.T) {
	t.Parallel()

	user := NewUser("alice", "hash")

	if user.Usename != "alice" {
		t.Errorf("Usename = %q, want %q", user.Usename, "alice")
	}

	if user.PasswordHash != "hash" {
		t.Errorf("PasswordHash = %q, want %q", user.PasswordHash, "hash")
	}

	if user.ID == (UserID{}) {
		t.Error("ID is empty, want a generated uuid")
	}
}

func TestObjectUploadMarkCompleted(t *testing.T) {
	t.Parallel()

	upload := NewObjectUpload("key")

	if upload.Status != UploadPending {
		t.Fatalf("status = %v, want pending", upload.Status)
	}

	if upload.CreatedBy != nil {
		t.Error("CreatedBy is not nil for an anonymous upload")
	}

	if err := upload.MarkCompleted(); err != nil {
		t.Fatalf("MarkCompleted: %v", err)
	}

	if upload.Status != UploadCompleted {
		t.Errorf("status = %v, want completed", upload.Status)
	}

	if err := upload.MarkCompleted(); !errors.Is(err, ErrUploadCompleted) {
		t.Errorf("second MarkCompleted: %v, want %v", err, ErrUploadCompleted)
	}
}

func TestNewUserObjectUpload(t *testing.T) {
	t.Parallel()

	user := NewUserID()
	upload := NewUserObjectUpload("key", user)

	if upload.CreatedBy == nil || *upload.CreatedBy != user {
		t.Errorf("CreatedBy = %v, want %v", upload.CreatedBy, user)
	}
}

func TestDefaultMeetingName(t *testing.T) {
	t.Parallel()

	moment := time.Date(2026, 12, 20, 15, 4, 0, 0, time.UTC)

	if got, want := DefaultMeetingName(moment), "Встреча 2026-12-20 15:04"; got != want {
		t.Errorf("DefaultMeetingName = %q, want %q", got, want)
	}
}

func TestNewMeeting(t *testing.T) {
	t.Parallel()

	creator := NewUserID()
	meeting := NewMeeting(creator)

	if meeting.CreatedBy != creator {
		t.Errorf("CreatedBy = %v, want %v", meeting.CreatedBy, creator)
	}

	if meeting.Name == "" {
		t.Error("Name is empty, want a default name")
	}

	if meeting.Status.State != MeetingCreated {
		t.Errorf("state = %v, want created", meeting.Status.State)
	}

	if meeting.Status.Step != MeetingProcessNoStep {
		t.Errorf("step = %v, want no step", meeting.Status.Step)
	}
}

func TestMeetingStartProcess(t *testing.T) {
	t.Parallel()

	t.Run("first start", func(t *testing.T) {
		t.Parallel()

		meeting := NewMeeting(NewUserID())
		meeting.StartProcess(MeetingProcessTranscribeStep)

		if meeting.Status.State != MeetingProcessing {
			t.Errorf("state = %v, want processing", meeting.Status.State)
		}

		if meeting.Status.Step != MeetingProcessTranscribeStep {
			t.Errorf("step = %v, want transcribe", meeting.Status.Step)
		}

		if meeting.Status.Attempt != 1 {
			t.Errorf("attempt = %d, want 1", meeting.Status.Attempt)
		}

		if meeting.Status.LastError != "" {
			t.Errorf("last error = %q, want empty", meeting.Status.LastError)
		}
	})

	t.Run("retry after a non-final failure increments the attempt", func(t *testing.T) {
		t.Parallel()

		meeting := NewMeeting(NewUserID())
		meeting.StartProcess(MeetingProcessTranscribeStep)
		meeting.FailProcess(errors.New("boom"), false)

		meeting.StartProcess(MeetingProcessTranscribeStep)

		if meeting.Status.Attempt != 2 {
			t.Errorf("attempt = %d, want 2", meeting.Status.Attempt)
		}

		if meeting.Status.State != MeetingProcessing {
			t.Errorf("state = %v, want processing", meeting.Status.State)
		}
	})

	t.Run("a new step resets the attempt and the last error", func(t *testing.T) {
		t.Parallel()

		meeting := NewMeeting(NewUserID())
		meeting.StartProcess(MeetingProcessTranscribeStep)
		meeting.FailProcess(errors.New("boom"), false)

		meeting.StartProcess(MeetingProcessSummaryStep)

		if meeting.Status.Step != MeetingProcessSummaryStep {
			t.Errorf("step = %v, want summary", meeting.Status.Step)
		}

		if meeting.Status.Attempt != 1 {
			t.Errorf("attempt = %d, want 1", meeting.Status.Attempt)
		}

		if meeting.Status.LastError != "" {
			t.Errorf("last error = %q, want empty", meeting.Status.LastError)
		}
	})

	t.Run("retry after a final failure starts from attempt 1", func(t *testing.T) {
		t.Parallel()

		meeting := NewMeeting(NewUserID())
		meeting.StartProcess(MeetingProcessTranscribeStep)
		meeting.FailProcess(errors.New("boom"), true)

		if err := meeting.RetryProcess(); err != nil {
			t.Fatalf("RetryProcess: %v", err)
		}

		meeting.StartProcess(MeetingProcessTranscribeStep)

		if meeting.Status.Attempt != 1 {
			t.Errorf("attempt = %d, want 1", meeting.Status.Attempt)
		}
	})
}

func TestMeetingFailProcess(t *testing.T) {
	t.Parallel()

	t.Run("non-final keeps processing state", func(t *testing.T) {
		t.Parallel()

		meeting := NewMeeting(NewUserID())
		meeting.StartProcess(MeetingProcessTranscribeStep)
		meeting.FailProcess(errors.New("boom"), false)

		if meeting.Status.State != MeetingProcessing {
			t.Errorf("state = %v, want processing", meeting.Status.State)
		}

		if meeting.Status.Step != MeetingProcessTranscribeStep {
			t.Errorf("step = %v, want transcribe", meeting.Status.Step)
		}

		if meeting.Status.LastError != "boom" {
			t.Errorf("last error = %q, want %q", meeting.Status.LastError, "boom")
		}
	})

	t.Run("final marks the meeting failed", func(t *testing.T) {
		t.Parallel()

		meeting := NewMeeting(NewUserID())
		meeting.StartProcess(MeetingProcessTranscribeStep)
		meeting.FailProcess(errors.New("boom"), true)

		if meeting.Status.State != MeetingFailed {
			t.Errorf("state = %v, want failed", meeting.Status.State)
		}

		if meeting.Status.Step != MeetingProcessNoStep {
			t.Errorf("step = %v, want no step", meeting.Status.Step)
		}
	})
}

func TestMeetingCompleteProcess(t *testing.T) {
	t.Parallel()

	meeting := NewMeeting(NewUserID())
	meeting.StartProcess(MeetingProcessSummaryStep)
	meeting.FailProcess(errors.New("boom"), false)
	meeting.CompleteProcess()

	if meeting.Status.State != MeetingCompleted {
		t.Errorf("state = %v, want completed", meeting.Status.State)
	}

	if meeting.Status.Step != MeetingProcessNoStep {
		t.Errorf("step = %v, want no step", meeting.Status.Step)
	}

	if meeting.Status.LastError != "" {
		t.Errorf("last error = %q, want empty", meeting.Status.LastError)
	}
}

func TestMeetingRetryProcess(t *testing.T) {
	t.Parallel()

	t.Run("only a failed meeting can be retried", func(t *testing.T) {
		t.Parallel()

		meeting := NewMeeting(NewUserID())

		if err := meeting.RetryProcess(); !errors.Is(err, ErrMeetingNotFailed) {
			t.Errorf("RetryProcess on a fresh meeting: %v, want %v", err, ErrMeetingNotFailed)
		}

		meeting.StartProcess(MeetingProcessTranscribeStep)

		if err := meeting.RetryProcess(); !errors.Is(err, ErrMeetingNotFailed) {
			t.Errorf("RetryProcess while processing: %v, want %v", err, ErrMeetingNotFailed)
		}
	})

	t.Run("a failed meeting is reset to created", func(t *testing.T) {
		t.Parallel()

		meeting := NewMeeting(NewUserID())
		meeting.StartProcess(MeetingProcessTranscribeStep)
		meeting.FailProcess(errors.New("boom"), true)

		if err := meeting.RetryProcess(); err != nil {
			t.Fatalf("RetryProcess: %v", err)
		}

		if meeting.Status.State != MeetingCreated {
			t.Errorf("state = %v, want created", meeting.Status.State)
		}

		if meeting.Status.Step != MeetingProcessNoStep {
			t.Errorf("step = %v, want no step", meeting.Status.Step)
		}

		if meeting.Status.LastError != "" {
			t.Errorf("last error = %q, want empty", meeting.Status.LastError)
		}
	})
}

func TestMeetingCanBeDeleted(t *testing.T) {
	t.Parallel()

	meeting := NewMeeting(NewUserID())

	if err := meeting.CanBeDeleted(); err != nil {
		t.Errorf("CanBeDeleted on a fresh meeting: %v, want nil", err)
	}

	meeting.StartProcess(MeetingProcessTranscribeStep)

	if err := meeting.CanBeDeleted(); !errors.Is(err, ErrMeetingProcessing) {
		t.Errorf("CanBeDeleted while processing: %v, want %v", err, ErrMeetingProcessing)
	}

	meeting.FailProcess(errors.New("boom"), true)

	if err := meeting.CanBeDeleted(); err != nil {
		t.Errorf("CanBeDeleted on a failed meeting: %v, want nil", err)
	}

	meeting.CompleteProcess()

	if err := meeting.CanBeDeleted(); err != nil {
		t.Errorf("CanBeDeleted on a completed meeting: %v, want nil", err)
	}
}

func TestMeetingRename(t *testing.T) {
	t.Parallel()

	meeting := NewMeeting(NewUserID())
	meeting.Rename("weekly sync")

	if meeting.Name != "weekly sync" {
		t.Errorf("name = %q, want %q", meeting.Name, "weekly sync")
	}

	// an empty name (e.g. an LLM summary without a title) keeps the old one
	meeting.Rename("")

	if meeting.Name != "weekly sync" {
		t.Errorf("name = %q, want %q", meeting.Name, "weekly sync")
	}
}

func TestMeetingAttachmentsGet(t *testing.T) {
	t.Parallel()

	audio := ObjectMetadata{Key: "audio-key"}

	meeting := NewMeeting(NewUserID())
	meeting.SetAudioMetadata(audio)

	if _, ok := meeting.Attachments.Get(AttachmentKindAudio); !ok {
		t.Error("Get(audio) = not ok, want ok")
	}

	if _, ok := meeting.Attachments.Get(AttachmentKindTranscription); ok {
		t.Error("Get(transcription) = ok, want not ok")
	}

	// an unknown kind must not panic and must report absence
	if _, ok := meeting.Attachments.Get("unknown"); ok {
		t.Error("Get(unknown) = ok, want not ok")
	}
}

func TestMeetingAttachmentsIter(t *testing.T) {
	t.Parallel()

	meeting := NewMeeting(NewUserID())
	meeting.SetAudioMetadata(ObjectMetadata{Key: "audio-key"})
	meeting.SetSummaryMetadata(ObjectMetadata{Key: "summary-key"})

	var kinds []AttachmentKind

	for kind, metadata := range meeting.Attachments.Iter() {
		kinds = append(kinds, kind)

		if metadata.Key == "" {
			t.Errorf("%v: empty key", kind)
		}
	}

	if len(kinds) != 2 ||
		kinds[0] != AttachmentKindAudio ||
		kinds[1] != AttachmentKindSummary {
		t.Errorf("kinds = %v, want [audio summary]", kinds)
	}

	// early termination must stop the iteration
	count := 0

	for range meeting.Attachments.Iter() {
		count++

		break
	}

	if count != 1 {
		t.Errorf("early break visited %d attachments, want 1", count)
	}
}

func TestParseMeetingSummary(t *testing.T) {
	t.Parallel()

	t.Run("valid", func(t *testing.T) {
		t.Parallel()

		summary, err := ParseMeetingSummary([]byte(
			`{"title":"T","summary":"S","topics":["a"],"decisions":[{"decision":"d","context":"c"}]}`,
		))

		if err != nil {
			t.Fatalf("ParseMeetingSummary: %v", err)
		}

		if summary.Title != "T" || summary.Summary != "S" {
			t.Errorf("summary = %+v", summary)
		}

		if len(summary.Topics) != 1 || len(summary.Decisions) != 1 {
			t.Errorf("summary = %+v", summary)
		}

		if summary.Decisions[0].Decision != "d" {
			t.Errorf("decision = %+v", summary.Decisions[0])
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		t.Parallel()

		if _, err := ParseMeetingSummary([]byte("{not json")); err == nil {
			t.Error("ParseMeetingSummary: no error, want one")
		}
	})
}
