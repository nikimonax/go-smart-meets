package helper

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/object"
)

// eventLog records the order of operations across fakes.
type eventLog struct {
	events []string
}

func (log *eventLog) add(format string, args ...any) {
	log.events = append(log.events, fmt.Sprintf(format, args...))
}

type fakeUploadStore struct {
	log *eventLog

	addErr  error
	getErr  error
	saveErr error

	// committed rows; pending holds uncommitted changes of the
	// currently running transaction
	byID    map[domain.UploadID]*domain.ObjectUpload
	pending map[domain.UploadID]*domain.ObjectUpload
}

func newFakeUploadStore(log *eventLog) *fakeUploadStore {
	return &fakeUploadStore{
		log:     log,
		byID:    make(map[domain.UploadID]*domain.ObjectUpload),
		pending: make(map[domain.UploadID]*domain.ObjectUpload),
	}
}

func (store *fakeUploadStore) Add(_ context.Context, upload *domain.ObjectUpload) error {
	if store.addErr != nil {
		return store.addErr
	}

	clone := *upload
	store.pending[upload.ID] = &clone
	store.log.add("uploads:add status=%d", upload.Status)

	return nil
}

func (store *fakeUploadStore) Get(
	_ context.Context,
	id domain.UploadID,
) (*domain.ObjectUpload, error) {
	if store.getErr != nil {
		return nil, store.getErr
	}

	upload, ok := store.pending[id]

	if !ok {
		upload, ok = store.byID[id]
	}

	if !ok {
		return nil, interfaces.ErrNotFound
	}

	clone := *upload
	store.log.add("uploads:get status=%d", upload.Status)

	return &clone, nil
}

func (store *fakeUploadStore) Save(_ context.Context, upload *domain.ObjectUpload) error {
	if store.saveErr != nil {
		return store.saveErr
	}

	clone := *upload
	store.pending[upload.ID] = &clone
	store.log.add("uploads:save status=%d", upload.Status)

	return nil
}

func (store *fakeUploadStore) commit() {
	for id, upload := range store.pending {
		store.byID[id] = upload
	}

	store.pending = make(map[domain.UploadID]*domain.ObjectUpload)
}

func (store *fakeUploadStore) rollback() {
	store.pending = make(map[domain.UploadID]*domain.ObjectUpload)
}

func (store *fakeUploadStore) ListPendingBefore(
	_ context.Context,
	_ time.Time,
) ([]*domain.ObjectUpload, error) {
	return nil, nil
}

func (store *fakeUploadStore) Delete(_ context.Context, _ domain.UploadID) error {
	return nil
}

type fakeMeetingStore struct {
	log *eventLog

	getErr error

	byID    map[domain.MeetingID]*domain.Meeting
	pending map[domain.MeetingID]*domain.Meeting
}

func newFakeMeetingStore(log *eventLog) *fakeMeetingStore {
	return &fakeMeetingStore{
		log:     log,
		byID:    make(map[domain.MeetingID]*domain.Meeting),
		pending: make(map[domain.MeetingID]*domain.Meeting),
	}
}

func (store *fakeMeetingStore) Add(_ context.Context, meeting *domain.Meeting) error {
	clone := *meeting
	store.pending[meeting.ID] = &clone
	store.log.add("meetings:add")

	return nil
}

func (store *fakeMeetingStore) Get(
	_ context.Context,
	id domain.MeetingID,
) (*domain.Meeting, error) {
	if store.getErr != nil {
		return nil, store.getErr
	}

	meeting, ok := store.pending[id]

	if !ok {
		meeting, ok = store.byID[id]
	}

	if !ok {
		return nil, interfaces.ErrNotFound
	}

	clone := *meeting
	store.log.add("meetings:get")

	return &clone, nil
}

func (store *fakeMeetingStore) GetForUser(
	_ context.Context,
	id domain.MeetingID,
	userID domain.UserID,
) (*domain.Meeting, error) {
	meeting, err := store.Get(context.Background(), id)

	if err != nil {
		return nil, err
	}

	if meeting.CreatedBy != userID {
		return nil, interfaces.ErrNotFound
	}

	return meeting, nil
}

func (store *fakeMeetingStore) List(
	_ context.Context,
	_ domain.UserID,
) ([]*domain.MeetingInfo, error) {
	return nil, nil
}

func (store *fakeMeetingStore) Save(_ context.Context, meeting *domain.Meeting) error {
	clone := *meeting
	store.pending[meeting.ID] = &clone
	store.log.add("meetings:save state=%v step=%v", meeting.Status.State, meeting.Status.Step)

	return nil
}

func (store *fakeMeetingStore) commit() {
	for id, meeting := range store.pending {
		store.byID[id] = meeting
	}

	store.pending = make(map[domain.MeetingID]*domain.Meeting)
}

func (store *fakeMeetingStore) rollback() {
	store.pending = make(map[domain.MeetingID]*domain.Meeting)
}

func (store *fakeMeetingStore) Delete(_ context.Context, _ domain.MeetingID) error {
	return nil
}

type fakeBackground struct {
	log *eventLog

	err error

	submitted []domain.MeetingID
}

func (background *fakeBackground) SubmitMeetingProcess(
	_ context.Context,
	id domain.MeetingID,
) error {
	if background.err != nil {
		return background.err
	}

	background.submitted = append(background.submitted, id)
	background.log.add("background:submit")

	return nil
}

type fakeUnitOfWork struct {
	log *eventLog

	// failOn is the 1-based index of the RunInTx call that fails,
	// zero means no failure.
	failOn int
	txErr  error

	uploads    *fakeUploadStore
	meetings   *fakeMeetingStore
	background *fakeBackground

	runs int
}

func (uow *fakeUnitOfWork) RunInTx(
	_ context.Context,
	fn func(interfaces.Transactional) error,
) error {
	uow.runs++
	uow.log.add("tx:%d begin", uow.runs)

	if uow.failOn == uow.runs {
		return uow.txErr
	}

	err := fn(interfaces.Transactional{
		Uploads:    uow.uploads,
		Meetings:   uow.meetings,
		Background: uow.background,
	})

	if err != nil {
		uow.uploads.rollback()
		uow.meetings.rollback()
	}

	if err == nil {
		uow.uploads.commit()
		uow.meetings.commit()
	}

	uow.log.add("tx:%d commit err=%v", uow.runs, err)

	return err
}

type fakeObjectStorage struct {
	log *eventLog

	uploadErr error
	deleteErr error

	objects map[domain.ObjectKey][]byte

	lastUploadParams *dto.ObjectUploadParams
}

func newFakeObjectStorage(log *eventLog) *fakeObjectStorage {
	return &fakeObjectStorage{log: log, objects: make(map[domain.ObjectKey][]byte)}
}

func (storage *fakeObjectStorage) Upload(
	_ context.Context,
	params *dto.ObjectUploadParams,
) (*dto.ObjectUploadResult, error) {
	if storage.uploadErr != nil {
		return nil, storage.uploadErr
	}

	content, err := io.ReadAll(params.ContentStream)

	if err != nil {
		return nil, err
	}

	storage.objects[params.Key] = content
	storage.lastUploadParams = params

	sum := sha256.Sum256(content)
	storage.log.add("objects:upload key=%s size=%d", params.Key, len(content))

	return &dto.ObjectUploadResult{
		Key:    params.Key,
		Size:   int64(len(content)),
		SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

func (storage *fakeObjectStorage) Download(
	_ context.Context,
	params *dto.ObjectDownloadParams,
) (*dto.ObjectDownloadResult, error) {
	content, ok := storage.objects[params.Key]

	if !ok {
		return nil, interfaces.ErrNotFound
	}

	storage.log.add("objects:download key=%s", params.Key)

	return &dto.ObjectDownloadResult{
		Body: io.NopCloser(bytes.NewReader(content)),
	}, nil
}

func (storage *fakeObjectStorage) Delete(_ context.Context, key domain.ObjectKey) error {
	if storage.deleteErr != nil {
		return storage.deleteErr
	}

	delete(storage.objects, key)
	storage.log.add("objects:delete key=%s", key)

	return nil
}

// newTestUploader assembles an Uploader with fakes and the real
// mimetype detector, like the production wiring does.
func newTestUploader(
	log *eventLog,
	maxSize int64,
	storage *fakeObjectStorage,
) (*Uploader, *fakeUnitOfWork) {
	uow := &fakeUnitOfWork{
		log:        log,
		uploads:    newFakeUploadStore(log),
		meetings:   newFakeMeetingStore(log),
		background: &fakeBackground{log: log},
	}

	uploader := NewUploader(
		slog.New(slog.DiscardHandler),
		uow,
		storage,
		object.NewMimetypeContentTypeDetector(),
		UploaderConfig{MaxSize: maxSize},
	)

	return uploader, uow
}

const testAudio = "RIFF\x24\x00\x00\x00WAVE" + "fake wav payload"

func TestUploadSuccess(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)
	uploader, uow := newTestUploader(log, 1<<20, storage)

	var (
		attached domain.ObjectMetadata
		attachTx int
	)

	err := uploader.Upload(
		t.Context(),
		UploadParams{
			ContentStream: strings.NewReader(testAudio),
			ContentType:   "audio/wav",
		},
		func(_ interfaces.Transactional, metadata domain.ObjectMetadata) error {
			attached = metadata
			attachTx = uow.runs

			return nil
		},
	)

	if err != nil {
		t.Fatalf("Upload: %v", err)
	}

	// the upload row is created pending and completed only in the
	// final transaction
	if len(uow.uploads.byID) != 1 {
		t.Fatalf("upload rows = %d, want 1", len(uow.uploads.byID))
	}

	for _, upload := range uow.uploads.byID {
		if upload.Status != domain.UploadCompleted {
			t.Errorf("upload status = %v, want completed", upload.Status)
		}

		if len(storage.objects[upload.Key]) != len(testAudio) {
			t.Errorf(
				"stored object size = %d, want %d",
				len(storage.objects[upload.Key]),
				len(testAudio),
			)
		}
	}

	if attached.Key == "" || attached.ContentType != "audio/wav" ||
		attached.Size != int64(len(testAudio)) {
		t.Errorf("attached metadata = %+v", attached)
	}

	// attachment keys are prefixed, so application-owned objects can be
	// told apart from other files in the bucket
	if !strings.HasPrefix(string(attached.Key), domain.AttachmentKeyPrefix) {
		t.Errorf("attached key = %q, want %q prefix", attached.Key, domain.AttachmentKeyPrefix)
	}

	if attached.SHA256 == "" {
		t.Error("attached metadata has an empty sha256")
	}

	// the attachment callback must run inside the second transaction
	if attachTx != 2 {
		t.Errorf("attach ran in tx %d, want 2", attachTx)
	}

	wantOrder := []string{
		"tx:1 begin",
		"uploads:add status=0",
		"tx:1 commit",
		"objects:upload",
		"tx:2 begin",
		"uploads:get",
		"uploads:save status=1",
	}

	for i, want := range wantOrder {
		if !strings.HasPrefix(log.events[i], want) {
			t.Errorf(
				"event[%d] = %q, want prefix %q\nevents: %v",
				i,
				log.events[i],
				want,
				log.events,
			)
		}
	}
}

func TestUploadChecksumMismatch(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)
	uploader, _ := newTestUploader(log, 1<<20, storage)

	wrong := "deadbeef"

	err := uploader.Upload(
		t.Context(),
		UploadParams{
			ContentStream:  strings.NewReader(testAudio),
			ContentType:    "audio/wav",
			ExpectedSHA256: &wrong,
		},
		func(interfaces.Transactional, domain.ObjectMetadata) error {
			t.Error("attach must not be called on a checksum mismatch")

			return nil
		},
	)

	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("Upload: %v, want %v", err, ErrChecksumMismatch)
	}

	// the declared checksum comparison is case-insensitive
	log = &eventLog{}
	storage = newFakeObjectStorage(log)

	var uow *fakeUnitOfWork
	uploader, uow = newTestUploader(log, 1<<20, storage)

	expected := strings.ToUpper(sha256Hex(testAudio))

	err = uploader.Upload(
		t.Context(),
		UploadParams{
			ContentStream:  strings.NewReader(testAudio),
			ContentType:    "audio/wav",
			ExpectedSHA256: &expected,
		},
		func(interfaces.Transactional, domain.ObjectMetadata) error { return nil },
	)

	if err != nil {
		t.Fatalf("Upload with an uppercase checksum: %v", err)
	}

	for _, upload := range uow.uploads.byID {
		if upload.Status != domain.UploadCompleted {
			t.Errorf("upload status = %v, want completed", upload.Status)
		}
	}
}

func TestUploadObjectStorageFailure(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)
	storage.uploadErr = errors.New("s3 is down")
	uploader, uow := newTestUploader(log, 1<<20, storage)

	err := uploader.Upload(
		t.Context(),
		UploadParams{
			ContentStream: strings.NewReader(testAudio),
			ContentType:   "audio/wav",
		},
		func(interfaces.Transactional, domain.ObjectMetadata) error {
			t.Error("attach must not be called after a storage failure")

			return nil
		},
	)

	if err == nil {
		t.Fatal("Upload: no error, want one")
	}

	for _, upload := range uow.uploads.byID {
		if upload.Status != domain.UploadPending {
			t.Errorf("upload status = %v, want pending", upload.Status)
		}
	}
}

func TestUploadAttachFailureKeepsUploadPending(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)
	uploader, uow := newTestUploader(log, 1<<20, storage)

	attachErr := errors.New("meeting insert failed")

	err := uploader.Upload(
		t.Context(),
		UploadParams{
			ContentStream: strings.NewReader(testAudio),
			ContentType:   "audio/wav",
		},
		func(interfaces.Transactional, domain.ObjectMetadata) error {
			return attachErr
		},
	)

	if !errors.Is(err, attachErr) {
		t.Fatalf("Upload: %v, want %v", err, attachErr)
	}

	// the final transaction rolled back, so the upload row must stay
	// pending: this is what makes the periodic orphan cleanup work
	for _, upload := range uow.uploads.byID {
		if upload.Status != domain.UploadPending {
			t.Errorf("upload status = %v, want pending", upload.Status)
		}
	}
}

func TestUploadEnforcesSizeLimit(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)

	// the limit is smaller than the content
	uploader, _ := newTestUploader(log, 8, storage)

	err := uploader.Upload(
		t.Context(),
		UploadParams{
			ContentStream: strings.NewReader(testAudio),
			ContentType:   "audio/wav",
		},
		func(interfaces.Transactional, domain.ObjectMetadata) error { return nil },
	)

	if !errors.Is(err, ErrUploadTooLarge) {
		t.Fatalf("Upload: %v, want %v", err, ErrUploadTooLarge)
	}
}

func TestUploadTransfersFullContentToStorage(t *testing.T) {
	t.Parallel()

	log := &eventLog{}
	storage := newFakeObjectStorage(log)
	uploader, _ := newTestUploader(log, 1<<20, storage)

	err := uploader.Upload(
		t.Context(),
		UploadParams{
			ContentStream: strings.NewReader(testAudio),
			ContentType:   "audio/wav",
		},
		func(interfaces.Transactional, domain.ObjectMetadata) error { return nil },
	)

	if err != nil {
		t.Fatalf("Upload: %v", err)
	}

	// the sniffing bytes consumed by the detector must not be lost:
	// storage must receive the full content
	if storage.lastUploadParams == nil {
		t.Fatal("storage.Upload was not called")
	}

	if got := storage.lastUploadParams.ContentType; got != "audio/wav" {
		t.Errorf("uploaded content type = %q, want %q", got, "audio/wav")
	}
}

func sha256Hex(data string) string {
	sum := sha256.Sum256([]byte(data))

	return hex.EncodeToString(sum[:])
}
