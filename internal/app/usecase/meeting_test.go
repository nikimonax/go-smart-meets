package usecase

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase/helper"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

func TestGetMeetingStatusUseCase(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	meeting := domain.NewMeeting(user)

	meetings := newFakeMeetings()
	meetings.byID[meeting.ID] = meeting

	usecase := NewGetMeetingStatusUseCase(testLogger(), meetings)

	status, err := usecase.Execute(t.Context(), dto.GetMeetingStatus{
		UserID:    user,
		MeetingID: meeting.ID,
	})

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if status.State != domain.MeetingCreated {
		t.Errorf("state = %v, want created", status.State)
	}

	t.Run("another user's meeting is not visible", func(t *testing.T) {
		_, err := usecase.Execute(t.Context(), dto.GetMeetingStatus{
			UserID:    domain.NewUserID(),
			MeetingID: meeting.ID,
		})

		if !errors.Is(err, interfaces.ErrNotFound) {
			t.Fatalf("Execute: %v, want %v", err, interfaces.ErrNotFound)
		}
	})
}

func TestListMeetingsUseCase(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()

	meetings := newFakeMeetings()

	for range 3 {
		meeting := domain.NewMeeting(user)
		meetings.byID[meeting.ID] = meeting
	}

	alien := domain.NewMeeting(domain.NewUserID())
	meetings.byID[alien.ID] = alien

	usecase := NewListMeetingsUseCase(testLogger(), meetings)

	infos, err := usecase.Execute(t.Context(), dto.ListMeetings{UserID: user})

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if len(infos) != 3 {
		t.Errorf("listed %d meetings, want 3", len(infos))
	}
}

func TestChatMeetingUseCase(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	meeting := domain.NewMeeting(user)

	t.Run("empty question", func(t *testing.T) {
		t.Parallel()

		agent := &fakeAgent{}
		usecase := NewChatMeetingUseCase(testLogger(), newFakeMeetings(), agent)

		for _, question := range []string{"", "   \t\n"} {
			_, err := usecase.Execute(t.Context(), dto.ChatMeeting{
				UserID:    user,
				MeetingID: meeting.ID,
				Question:  question,
			})

			if !errors.Is(err, ErrEmptyQuestion) {
				t.Fatalf("Execute(%q): %v, want %v", question, err, ErrEmptyQuestion)
			}
		}

		if agent.calls != 0 {
			t.Error("the agent was called with an empty question")
		}
	})

	t.Run("no access to the meeting", func(t *testing.T) {
		t.Parallel()

		usecase := NewChatMeetingUseCase(testLogger(), newFakeMeetings(), &fakeAgent{})

		_, err := usecase.Execute(t.Context(), dto.ChatMeeting{
			UserID:    user,
			MeetingID: meeting.ID,
			Question:  "what was discussed?",
		})

		if !errors.Is(err, interfaces.ErrNotFound) {
			t.Fatalf("Execute: %v, want %v", err, interfaces.ErrNotFound)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		meetings := newFakeMeetings()
		meetings.byID[meeting.ID] = meeting

		agent := &fakeAgent{answer: "42"}
		usecase := NewChatMeetingUseCase(testLogger(), meetings, agent)

		result, err := usecase.Execute(t.Context(), dto.ChatMeeting{
			UserID:    user,
			MeetingID: meeting.ID,
			Question:  "what was discussed?",
		})

		if err != nil {
			t.Fatalf("Execute: %v", err)
		}

		if result.Answer != "42" {
			t.Errorf("answer = %q, want %q", result.Answer, "42")
		}

		if agent.lastQuestion != "what was discussed?" {
			t.Errorf("agent question = %q", agent.lastQuestion)
		}
	})
}

func TestFindMeetingAttachmentUseCase(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()

	newMeeting := func() (*domain.Meeting, *fakeMeetings) {
		meeting := domain.NewMeeting(user)
		meeting.SetTranscriptionMetadata(domain.ObjectMetadata{Key: "transcript-key"})
		meeting.SetSummaryMetadata(domain.ObjectMetadata{Key: "summary-key"})

		meetings := newFakeMeetings()
		meetings.byID[meeting.ID] = meeting

		return meeting, meetings
	}

	t.Run("empty query", func(t *testing.T) {
		t.Parallel()

		usecase := NewFindMeetingAttachmentUseCase(
			testLogger(),
			newFakeMeetings(),
			newFakeObjects(),
			&fakeSearch{},
		)

		_, err := usecase.Execute(t.Context(), dto.FindMeetingAttachment{
			UserID: user,
			Query:  "",
		})

		if !errors.Is(err, ErrEmptyQuery) {
			t.Fatalf("Execute: %v, want %v", err, ErrEmptyQuery)
		}
	})

	t.Run("audio search is not supported", func(t *testing.T) {
		t.Parallel()

		usecase := NewFindMeetingAttachmentUseCase(
			testLogger(),
			newFakeMeetings(),
			newFakeObjects(),
			&fakeSearch{},
		)

		_, err := usecase.Execute(t.Context(), dto.FindMeetingAttachment{
			UserID: user,
			Kind:   domain.AttachmentKindAudio,
			Query:  "anything",
		})

		if err == nil || strings.Contains(err.Error(), "%!") {
			t.Fatalf("Execute: %v", err)
		}
	})

	t.Run("missing attachment", func(t *testing.T) {
		t.Parallel()

		meeting := domain.NewMeeting(user)
		meetings := newFakeMeetings()
		meetings.byID[meeting.ID] = meeting

		usecase := NewFindMeetingAttachmentUseCase(
			testLogger(),
			meetings,
			newFakeObjects(),
			&fakeSearch{},
		)

		_, err := usecase.Execute(t.Context(), dto.FindMeetingAttachment{
			UserID:    user,
			MeetingID: meeting.ID,
			Kind:      domain.AttachmentKindTranscription,
			Query:     "budget",
		})

		if !errors.Is(err, ErrNoAttachment) {
			t.Fatalf("Execute: %v, want %v", err, ErrNoAttachment)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		meeting, meetings := newMeeting()

		objects := newFakeObjects()
		objects.objects["transcript-key"] = []byte("the budget was approved")

		search := &fakeSearch{
			matches: []dto.Match{{LineNumber: 1, Snippet: "the budget was approved", Score: 1}},
		}

		usecase := NewFindMeetingAttachmentUseCase(testLogger(), meetings, objects, search)

		matches, err := usecase.Execute(t.Context(), dto.FindMeetingAttachment{
			UserID:    user,
			MeetingID: meeting.ID,
			Kind:      domain.AttachmentKindTranscription,
			Query:     "budget",
		})

		if err != nil {
			t.Fatalf("Execute: %v", err)
		}

		if len(matches) != 1 {
			t.Fatalf("matches = %v", matches)
		}

		if search.lastQuery != "budget" {
			t.Errorf("search query = %q", search.lastQuery)
		}

		if search.lastReader != "the budget was approved" {
			t.Errorf("search content = %q", search.lastReader)
		}
	})

	t.Run("summary is searchable too", func(t *testing.T) {
		t.Parallel()

		meeting, meetings := newMeeting()

		objects := newFakeObjects()
		objects.objects["summary-key"] = []byte("{}")

		usecase := NewFindMeetingAttachmentUseCase(
			testLogger(),
			meetings,
			objects,
			&fakeSearch{},
		)

		_, err := usecase.Execute(t.Context(), dto.FindMeetingAttachment{
			UserID:    user,
			MeetingID: meeting.ID,
			Kind:      domain.AttachmentKindSummary,
			Query:     "topic",
		})

		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
	})
}

func TestGetMeetingAttachmentUseCase(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()
	meeting := domain.NewMeeting(user)
	meeting.SetSummaryMetadata(domain.ObjectMetadata{
		Key:         "summary-key",
		ContentType: "application/json",
	})

	meetings := newFakeMeetings()
	meetings.byID[meeting.ID] = meeting

	objects := newFakeObjects()
	objects.objects["summary-key"] = []byte(`{"title":"T"}`)

	usecase := NewGetMeetingAttachmentUseCase(testLogger(), meetings, objects)

	result, err := usecase.Execute(t.Context(), dto.GetMeetingAttachment{
		UserID:    user,
		MeetingID: meeting.ID,
		Kind:      domain.AttachmentKindSummary,
	})

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if result.Metadata.Key != "summary-key" {
		t.Errorf("metadata key = %q", result.Metadata.Key)
	}

	if result.ContentStream == nil {
		t.Error("content stream is nil")
	}

	t.Run("missing attachment", func(t *testing.T) {
		_, err := usecase.Execute(t.Context(), dto.GetMeetingAttachment{
			UserID:    user,
			MeetingID: meeting.ID,
			Kind:      domain.AttachmentKindAudio,
		})

		if !errors.Is(err, ErrNoAttachment) {
			t.Fatalf("Execute: %v, want %v", err, ErrNoAttachment)
		}
	})
}

func TestDeleteMeetingUseCase(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()

	newMeeting := func() (*domain.Meeting, *fakeMeetings) {
		meeting := domain.NewMeeting(user)
		meeting.SetAudioMetadata(domain.ObjectMetadata{Key: "audio-key"})
		meeting.SetTranscriptionMetadata(domain.ObjectMetadata{Key: "transcript-key"})
		// an attachment shared with another meeting must not be
		// deduplicated here: the repository handles object references

		meetings := newFakeMeetings()
		meetings.byID[meeting.ID] = meeting

		return meeting, meetings
	}

	t.Run("success purges the objects best-effort", func(t *testing.T) {
		t.Parallel()

		meeting, meetings := newMeeting()

		objects := newFakeObjects()
		objects.objects["audio-key"] = []byte{}
		objects.objects["transcript-key"] = []byte{}

		uow := newFakeUow()
		uow.meetings = meetings

		usecase := NewDeleteMeetingUseCase(testLogger(), uow, objects)

		if err := usecase.Execute(t.Context(), dto.DeleteMeeting{
			UserID:    user,
			MeetingID: meeting.ID,
		}); err != nil {
			t.Fatalf("Execute: %v", err)
		}

		if _, ok := meetings.byID[meeting.ID]; ok {
			t.Error("the meeting row was not removed")
		}

		if len(objects.deleted) != 2 {
			t.Errorf("deleted objects = %v, want both attachment keys", objects.deleted)
		}
	})

	t.Run("missing objects do not fail the purge", func(t *testing.T) {
		t.Parallel()

		meeting, meetings := newMeeting()

		objects := newFakeObjects()
		objects.objects["audio-key"] = []byte{}

		uow := newFakeUow()
		uow.meetings = meetings

		usecase := NewDeleteMeetingUseCase(testLogger(), uow, objects)

		if err := usecase.Execute(t.Context(), dto.DeleteMeeting{
			UserID:    user,
			MeetingID: meeting.ID,
		}); err != nil {
			t.Fatalf("Execute: %v, want the deletion to succeed", err)
		}

		if len(objects.deleted) != 1 || objects.deleted[0] != "audio-key" {
			t.Errorf("deleted objects = %v, want [audio-key]", objects.deleted)
		}
	})

	t.Run("a storage failure does not fail the request", func(t *testing.T) {
		t.Parallel()

		meeting, meetings := newMeeting()

		objects := newFakeObjects()
		objects.deleteErr = errors.New("s3 is down")

		uow := newFakeUow()
		uow.meetings = meetings

		usecase := NewDeleteMeetingUseCase(testLogger(), uow, objects)

		if err := usecase.Execute(t.Context(), dto.DeleteMeeting{
			UserID:    user,
			MeetingID: meeting.ID,
		}); err != nil {
			t.Fatalf("Execute: %v, want the deletion to succeed", err)
		}

		if _, ok := meetings.byID[meeting.ID]; ok {
			t.Error("the meeting row was not removed")
		}
	})

	t.Run("a processing meeting cannot be deleted", func(t *testing.T) {
		t.Parallel()

		meeting, meetings := newMeeting()
		meeting.StartProcess(domain.MeetingProcessTranscribeStep)

		objects := newFakeObjects()
		uow := newFakeUow()
		uow.meetings = meetings

		usecase := NewDeleteMeetingUseCase(testLogger(), uow, objects)

		err := usecase.Execute(t.Context(), dto.DeleteMeeting{
			UserID:    user,
			MeetingID: meeting.ID,
		})

		if !errors.Is(err, domain.ErrMeetingProcessing) {
			t.Fatalf("Execute: %v, want %v", err, domain.ErrMeetingProcessing)
		}

		if _, ok := meetings.byID[meeting.ID]; !ok {
			t.Error("the processing meeting row was removed")
		}

		if len(objects.deleted) != 0 {
			t.Error("objects were deleted for a processing meeting")
		}
	})

	t.Run("no access", func(t *testing.T) {
		t.Parallel()

		meeting, meetings := newMeeting()

		objects := newFakeObjects()
		uow := newFakeUow()
		uow.meetings = meetings

		usecase := NewDeleteMeetingUseCase(testLogger(), uow, objects)

		err := usecase.Execute(t.Context(), dto.DeleteMeeting{
			UserID:    domain.NewUserID(),
			MeetingID: meeting.ID,
		})

		if !errors.Is(err, interfaces.ErrNotFound) {
			t.Fatalf("Execute: %v, want %v", err, interfaces.ErrNotFound)
		}

		if len(objects.deleted) != 0 {
			t.Error("objects were deleted for an access-denied meeting")
		}
	})
}

func TestRetryMeetingUseCase(t *testing.T) {
	t.Parallel()

	user := domain.NewUserID()

	newFailedMeeting := func() (*domain.Meeting, *fakeMeetings, *fakeUow) {
		meeting := domain.NewMeeting(user)
		meeting.StartProcess(domain.MeetingProcessTranscribeStep)
		meeting.FailProcess(errors.New("boom"), true)

		meetings := newFakeMeetings()
		meetings.byID[meeting.ID] = meeting

		uow := newFakeUow()
		uow.meetings = meetings

		return meeting, meetings, uow
	}

	t.Run("success resubmits the job", func(t *testing.T) {
		t.Parallel()

		meeting, meetings, uow := newFailedMeeting()

		usecase := NewRetryMeetingUseCase(testLogger(), uow)

		if err := usecase.Execute(t.Context(), dto.RetryMeeting{
			UserID:    user,
			MeetingID: meeting.ID,
		}); err != nil {
			t.Fatalf("Execute: %v", err)
		}

		saved := meetings.byID[meeting.ID]

		if saved.Status.State != domain.MeetingCreated {
			t.Errorf("state = %v, want created", saved.Status.State)
		}

		if len(uow.background.submitted) != 1 ||
			uow.background.submitted[0] != meeting.ID {
			t.Errorf("submitted = %v, want [%v]", uow.background.submitted, meeting.ID)
		}
	})

	t.Run("only failed meetings can be retried", func(t *testing.T) {
		t.Parallel()

		meeting := domain.NewMeeting(user)
		meetings := newFakeMeetings()
		meetings.byID[meeting.ID] = meeting

		uow := newFakeUow()
		uow.meetings = meetings

		usecase := NewRetryMeetingUseCase(testLogger(), uow)

		err := usecase.Execute(t.Context(), dto.RetryMeeting{
			UserID:    user,
			MeetingID: meeting.ID,
		})

		if !errors.Is(err, domain.ErrMeetingNotFailed) {
			t.Fatalf("Execute: %v, want %v", err, domain.ErrMeetingNotFailed)
		}

		if len(uow.background.submitted) != 0 {
			t.Error("the job was submitted despite the domain error")
		}
	})

	t.Run("no access", func(t *testing.T) {
		t.Parallel()

		meeting, _, uow := newFailedMeeting()

		usecase := NewRetryMeetingUseCase(testLogger(), uow)

		err := usecase.Execute(t.Context(), dto.RetryMeeting{
			UserID:    domain.NewUserID(),
			MeetingID: meeting.ID,
		})

		if !errors.Is(err, interfaces.ErrNotFound) {
			t.Fatalf("Execute: %v, want %v", err, interfaces.ErrNotFound)
		}

		if len(uow.background.submitted) != 0 {
			t.Error("the job was submitted for a foreign meeting")
		}
	})
}

func TestOrphanCleanupUseCase(t *testing.T) {
	t.Parallel()

	t.Run("removes only stale pending uploads", testOrphanCleanupStaleUploads)
	t.Run("completed uploads are never touched", testOrphanCleanupKeepsCompleted)
	t.Run(
		"an upload without the object in the storage is still removed",
		testOrphanCleanupMissingObject,
	)
	t.Run("a failing delete does not block the whole cycle", testOrphanCleanupFailingDelete)
	t.Run("removes orphan object rows", testOrphanCleanupOrphanObjects)
	t.Run(
		"a failing orphan object delete does not block the rest",
		testOrphanCleanupFailingObjectDelete,
	)
}

func newOrphanCleanup(
	t *testing.T,
) (*OrphanCleanupUseCase, *fakeUploads, *fakeObjects, *fakeObjectRows) {
	t.Helper()

	uploads := newFakeUploads()
	objects := newFakeObjects()
	objectRows := newFakeObjectRows()

	return NewOrphanCleanupUseCase(
		testLogger(), objects, uploads, objectRows,
	), uploads, objects, objectRows
}

func seedStaleUpload(
	uploads *fakeUploads,
	objects *fakeObjects,
	key string,
	age time.Duration,
) *domain.ObjectUpload {
	upload := domain.NewObjectUpload(key)
	upload.CreatedAt = time.Now().Add(-age)
	uploads.byID[upload.ID] = upload
	objects.objects[key] = []byte{}

	return upload
}

func seedObjectRow(
	objects *fakeObjects,
	objectRows *fakeObjectRows,
	key domain.ObjectKey,
	age time.Duration,
) {
	objectRows.rows[key] = time.Now().Add(-age)
	objects.objects[key] = []byte{}
}

func testOrphanCleanupStaleUploads(t *testing.T) {
	t.Parallel()

	usecase, uploads, objects, objectRows := newOrphanCleanup(t)

	stale := seedStaleUpload(uploads, objects, "stale-key", 48*time.Hour)
	seedStaleUpload(uploads, objects, "fresh-key", time.Minute)

	if err := usecase.Execute(t.Context(), 24*time.Hour); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if len(objects.deleted) != 1 || objects.deleted[0] != "stale-key" {
		t.Errorf("deleted = %v, want [stale-key]", objects.deleted)
	}

	if _, ok := uploads.byID[stale.ID]; ok {
		t.Error("the stale upload row was not removed")
	}

	if _, ok := objects.objects["fresh-key"]; !ok {
		t.Error("the fresh object was removed")
	}

	if len(objectRows.deleted) != 0 {
		t.Errorf("object rows deleted = %v, want none", objectRows.deleted)
	}
}

func testOrphanCleanupKeepsCompleted(t *testing.T) {
	t.Parallel()

	usecase, uploads, objects, _ := newOrphanCleanup(t)

	completed := domain.NewObjectUpload("completed-key")
	completed.CreatedAt = time.Now().Add(-72 * time.Hour)

	if err := completed.MarkCompleted(); err != nil {
		t.Fatalf("seed: %v", err)
	}

	uploads.byID[completed.ID] = completed

	if err := usecase.Execute(t.Context(), 24*time.Hour); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if len(objects.deleted) != 0 {
		t.Errorf("deleted = %v, want none", objects.deleted)
	}
}

func testOrphanCleanupMissingObject(t *testing.T) {
	t.Parallel()

	usecase, uploads, objects, _ := newOrphanCleanup(t)

	// the upload row was created, but the content never reached the
	// storage (e.g. a crash in between): the storage reports the
	// missing object, but the cleanup still removes the row
	missing := seedStaleUpload(uploads, objects, "missing-key", 48*time.Hour)
	delete(objects.objects, "missing-key")

	if err := usecase.Execute(t.Context(), 24*time.Hour); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if _, ok := uploads.byID[missing.ID]; ok {
		t.Error("the upload row was not removed")
	}

	if len(objects.deleted) != 0 {
		t.Errorf("deleted = %v, want none", objects.deleted)
	}
}

func testOrphanCleanupFailingDelete(t *testing.T) {
	t.Parallel()

	usecase, uploads, objects, _ := newOrphanCleanup(t)

	seedStaleUpload(uploads, objects, "broken-key", 48*time.Hour)
	good := seedStaleUpload(uploads, objects, "good-key", 48*time.Hour)

	// emulates a permanent failure on a single object: the cleanup
	// logs the error, keeps the failed upload row and continues with
	// the remaining uploads
	storageErr := errors.New("storage unavailable")
	objects.deleteErrFor["broken-key"] = storageErr

	err := usecase.Execute(t.Context(), 24*time.Hour)

	if !errors.Is(err, storageErr) {
		t.Fatalf("Execute: %v, want %v", err, storageErr)
	}

	if len(objects.deleted) != 1 || objects.deleted[0] != "good-key" {
		t.Errorf("deleted = %v, want [good-key]", objects.deleted)
	}

	if len(uploads.byID) != 1 {
		t.Errorf("upload rows left = %d, want 1 (the failed one)", len(uploads.byID))
	}

	if _, ok := uploads.byID[good.ID]; ok {
		t.Error("the good upload row was not removed")
	}
}

func testOrphanCleanupOrphanObjects(t *testing.T) {
	t.Parallel()

	usecase, uploads, objects, objectRows := newOrphanCleanup(t)

	seedStaleUpload(uploads, objects, "stale-upload-key", 48*time.Hour)

	// the object of a replaced attachment: nobody references it
	// anymore and it is old enough to be cleaned up
	seedObjectRow(objects, objectRows, "orphan-key", 48*time.Hour)

	// still referenced by a meeting attachment
	seedObjectRow(objects, objectRows, "referenced-key", 48*time.Hour)
	objectRows.referenced["referenced-key"] = true

	// orphan, but created too recently
	seedObjectRow(objects, objectRows, "fresh-orphan-key", time.Minute)

	if err := usecase.Execute(t.Context(), 24*time.Hour); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if len(objects.deleted) != 2 || objects.deleted[0] != "stale-upload-key" {
		t.Errorf("deleted = %v, want [stale-upload-key orphan-key]", objects.deleted)
	}

	if len(objectRows.deleted) != 1 || objectRows.deleted[0] != "orphan-key" {
		t.Errorf("object rows deleted = %v, want [orphan-key]", objectRows.deleted)
	}

	if _, ok := objectRows.rows["referenced-key"]; !ok {
		t.Error("the referenced object row was removed")
	}

	if _, ok := objectRows.rows["fresh-orphan-key"]; !ok {
		t.Error("the fresh orphan object row was removed")
	}
}

func testOrphanCleanupFailingObjectDelete(t *testing.T) {
	t.Parallel()

	usecase, _, objects, objectRows := newOrphanCleanup(t)

	seedObjectRow(objects, objectRows, "broken-orphan-key", 48*time.Hour)
	seedObjectRow(objects, objectRows, "good-orphan-key", 48*time.Hour)

	storageErr := errors.New("storage unavailable")
	objects.deleteErrFor["broken-orphan-key"] = storageErr

	err := usecase.Execute(t.Context(), 24*time.Hour)

	if !errors.Is(err, storageErr) {
		t.Fatalf("Execute: %v, want %v", err, storageErr)
	}

	if len(objects.deleted) != 1 || objects.deleted[0] != "good-orphan-key" {
		t.Errorf("deleted = %v, want [good-orphan-key]", objects.deleted)
	}

	if len(objectRows.deleted) != 1 || objectRows.deleted[0] != "good-orphan-key" {
		t.Errorf("object rows deleted = %v, want [good-orphan-key]", objectRows.deleted)
	}

	if _, ok := objectRows.rows["broken-orphan-key"]; !ok {
		t.Error("the failed orphan object row was removed")
	}
}

func newCreateMeetingUsecase() (*CreateMeetingUseCase, *fakeUow, *fakeObjects) {
	uow := newFakeUow()
	objects := newFakeObjects()

	usecase := NewCreateMeetingUseCase(
		testLogger(),
		uow,
		objects,
		detectorForTest(),
		helper.UploaderConfig{MaxSize: 1 << 20},
	)

	return usecase, uow, objects
}

func TestCreateMeetingUseCase(t *testing.T) {
	t.Parallel()

	t.Run("success creates a meeting and submits processing", testCreateMeetingSuccess)
	t.Run("not audio content is rejected", testCreateMeetingNotAudio)
	t.Run(
		"background submission failure rolls the creation back",
		testCreateMeetingSubmissionFailure,
	)
}

func testCreateMeetingSuccess(t *testing.T) {
	t.Parallel()

	const wav = "RIFF\x24\x00\x00\x00WAVEfake payload"

	user := domain.NewUserID()
	usecase, uow, objects := newCreateMeetingUsecase()

	result, err := usecase.Execute(t.Context(), dto.CreateMeeting{
		UserID:             user,
		AudioContentStream: strings.NewReader(wav),
		AudioContentType:   "audio/wav",
	})

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	meeting, ok := uow.meetings.byID[result.MeetingID]

	if !ok {
		t.Fatal("the meeting was not created")
	}

	if meeting.CreatedBy != user {
		t.Errorf("created by = %v, want %v", meeting.CreatedBy, user)
	}

	if meeting.Attachments.Audio == nil || meeting.Attachments.Audio.Key == "" {
		t.Fatal("audio metadata is not attached")
	}

	if _, uploaded := objects.objects[meeting.Attachments.Audio.Key]; !uploaded {
		t.Error("the audio object is not in storage")
	}

	if len(uow.background.submitted) != 1 ||
		uow.background.submitted[0] != meeting.ID {
		t.Errorf("submitted = %v, want [%v]", uow.background.submitted, meeting.ID)
	}

	// the upload row must be completed at the end of the flow
	var completed int

	for _, upload := range uow.uploads.byID {
		if upload.Status == domain.UploadCompleted {
			completed++
		}
	}

	if completed != 1 {
		t.Errorf("completed uploads = %d, want 1", completed)
	}
}

func testCreateMeetingNotAudio(t *testing.T) {
	t.Parallel()

	usecase, uow, _ := newCreateMeetingUsecase()

	_, err := usecase.Execute(t.Context(), dto.CreateMeeting{
		UserID:             domain.NewUserID(),
		AudioContentStream: strings.NewReader("this is not audio at all"),
		AudioContentType:   "audio/mpeg",
	})

	if !errors.Is(err, helper.ErrContentTypeMismatch) {
		t.Fatalf("Execute: %v, want %v", err, helper.ErrContentTypeMismatch)
	}

	if len(uow.meetings.byID) != 0 {
		t.Error("a meeting was created from invalid content")
	}
}

func testCreateMeetingSubmissionFailure(t *testing.T) {
	t.Parallel()

	const wav = "RIFF\x24\x00\x00\x00WAVEfake payload"

	usecase, uow, objects := newCreateMeetingUsecase()
	uow.background.err = errors.New("queue is down")

	_, err := usecase.Execute(t.Context(), dto.CreateMeeting{
		UserID:             domain.NewUserID(),
		AudioContentStream: strings.NewReader(wav),
		AudioContentType:   "audio/wav",
	})

	if err == nil {
		t.Fatal("Execute: no error, want one")
	}

	if len(uow.meetings.byID) != 0 {
		t.Errorf("meetings = %d, want 0", len(uow.meetings.byID))
	}

	if len(objects.objects) != 1 {
		// KNOWN SHARP EDGE: the object is uploaded before the final
		// transaction, so a submission failure leaves an orphan
		// object behind; the upload row stays pending and is
		// cleaned up by OrphanCleanupUseCase.
		t.Errorf("objects = %d, want 1 orphan", len(objects.objects))
	}
}
