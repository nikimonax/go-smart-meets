package usecase

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/object"
)

func testLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func detectorForTest() interfaces.ContentTypeDetector {
	return object.NewMimetypeContentTypeDetector()
}

// fakePassword is a deterministic password security stub: the hash of
// a password is "hash:<password>".
type fakePassword struct {
	strengthErr error
	hashErr     error
	verifyErr   error
}

func (security *fakePassword) CheckStrength(password string) error {
	if security.strengthErr != nil {
		return security.strengthErr
	}

	if password == "weak" {
		return errors.New("too short")
	}

	return nil
}

func (security *fakePassword) CalculateHash(password string) (string, error) {
	if security.hashErr != nil {
		return "", security.hashErr
	}

	return "hash:" + password, nil
}

func (security *fakePassword) Verify(password, passwordHash string) (bool, error) {
	if security.verifyErr != nil {
		return false, security.verifyErr
	}

	return passwordHash == "hash:"+password, nil
}

type fakeUsers struct {
	addErr error
	getErr error

	byID       map[domain.UserID]*domain.User
	byUsername map[string]domain.UserID
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{
		byID:       make(map[domain.UserID]*domain.User),
		byUsername: make(map[string]domain.UserID),
	}
}

func (users *fakeUsers) Add(_ context.Context, user *domain.User) error {
	if users.addErr != nil {
		return users.addErr
	}

	if _, taken := users.byUsername[user.Usename]; taken {
		return interfaces.ErrAlreadyExists
	}

	clone := *user
	users.byID[user.ID] = &clone
	users.byUsername[user.Usename] = user.ID

	return nil
}

func (users *fakeUsers) Get(_ context.Context, id domain.UserID) (*domain.User, error) {
	if users.getErr != nil {
		return nil, users.getErr
	}

	user, ok := users.byID[id]

	if !ok {
		return nil, interfaces.ErrNotFound
	}

	clone := *user

	return &clone, nil
}

func (users *fakeUsers) GetByUsername(
	_ context.Context,
	username string,
) (*domain.User, error) {
	if users.getErr != nil {
		return nil, users.getErr
	}

	id, ok := users.byUsername[username]

	if !ok {
		return nil, interfaces.ErrNotFound
	}

	clone := *users.byID[id]

	return &clone, nil
}

type fakeTokens struct {
	issueErr  error
	verifyErr error

	ttl time.Duration

	// accessTokenByUser maps a user to their latest access token
	lastPair map[domain.UserID]dto.TokenPair
}

func newFakeTokens() *fakeTokens {
	return &fakeTokens{ttl: time.Hour, lastPair: make(map[domain.UserID]dto.TokenPair)}
}

func (tokens *fakeTokens) Issue(_ context.Context, userID domain.UserID) (dto.TokenPair, error) {
	if tokens.issueErr != nil {
		return dto.TokenPair{}, tokens.issueErr
	}

	pair := dto.TokenPair{
		AccessToken:  "access:" + userID.String(),
		RefreshToken: "refresh:" + userID.String(),
	}

	tokens.lastPair[userID] = pair

	return pair, nil
}

func (tokens *fakeTokens) VerifyAccessToken(
	_ context.Context,
	token string,
) (domain.UserID, error) {
	if tokens.verifyErr != nil {
		return domain.UserID{}, tokens.verifyErr
	}

	if !strings.HasPrefix(token, "access:") {
		return domain.UserID{}, interfaces.ErrInvalidToken
	}

	// the tests do not need real parsing
	return domain.NewUserID(), nil
}

func (tokens *fakeTokens) RefreshTokenTTL() time.Duration {
	return tokens.ttl
}

// fakeRefreshStore mimics a Redis-backed store with atomic Take.
type fakeRefreshStore struct {
	err error

	tokens map[string]domain.UserID

	lastTTL time.Duration

	mu sync.Mutex
}

func newFakeRefreshStore() *fakeRefreshStore {
	return &fakeRefreshStore{tokens: make(map[string]domain.UserID)}
}

func (store *fakeRefreshStore) Save(
	_ context.Context,
	token string,
	userID domain.UserID,
	ttl time.Duration,
) error {
	store.mu.Lock()
	defer store.mu.Unlock()

	if store.err != nil {
		return store.err
	}

	store.tokens[token] = userID
	store.lastTTL = ttl

	return nil
}

func (store *fakeRefreshStore) Get(_ context.Context, token string) (domain.UserID, error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	userID, ok := store.tokens[token]

	if !ok {
		return domain.UserID{}, interfaces.ErrNotFound
	}

	return userID, nil
}

func (store *fakeRefreshStore) Take(_ context.Context, token string) (domain.UserID, error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	if store.err != nil {
		return domain.UserID{}, store.err
	}

	userID, ok := store.tokens[token]

	if !ok {
		return domain.UserID{}, interfaces.ErrNotFound
	}

	delete(store.tokens, token)

	return userID, nil
}

func (store *fakeRefreshStore) Delete(_ context.Context, token string) error {
	store.mu.Lock()
	defer store.mu.Unlock()

	delete(store.tokens, token)

	return nil
}

type fakeMeetings struct {
	addErr error

	// committed rows; pending holds uncommitted changes of the
	// currently running transaction
	byID    map[domain.MeetingID]*domain.Meeting
	pending map[domain.MeetingID]*domain.Meeting
	deleted map[domain.MeetingID]bool
}

func newFakeMeetings() *fakeMeetings {
	return &fakeMeetings{
		byID:    make(map[domain.MeetingID]*domain.Meeting),
		pending: make(map[domain.MeetingID]*domain.Meeting),
		deleted: make(map[domain.MeetingID]bool),
	}
}

func (meetings *fakeMeetings) Add(_ context.Context, meeting *domain.Meeting) error {
	if meetings.addErr != nil {
		return meetings.addErr
	}

	clone := *meeting
	meetings.pending[meeting.ID] = &clone

	return nil
}

func (meetings *fakeMeetings) Get(_ context.Context, id domain.MeetingID) (*domain.Meeting, error) {
	meeting, ok := meetings.pending[id]

	if !ok {
		meeting, ok = meetings.byID[id]
	}

	if !ok {
		return nil, interfaces.ErrNotFound
	}

	clone := *meeting

	return &clone, nil
}

func (meetings *fakeMeetings) GetForUser(
	_ context.Context,
	id domain.MeetingID,
	userID domain.UserID,
) (*domain.Meeting, error) {
	meeting, ok := meetings.pending[id]

	if !ok {
		meeting, ok = meetings.byID[id]
	}

	if !ok || meeting.CreatedBy != userID {
		return nil, interfaces.ErrNotFound
	}

	clone := *meeting

	return &clone, nil
}

func (meetings *fakeMeetings) List(
	_ context.Context,
	userID domain.UserID,
) ([]*domain.MeetingInfo, error) {
	var infos []*domain.MeetingInfo

	for _, meeting := range meetings.byID {
		if meeting.CreatedBy == userID {
			clone := meeting.MeetingInfo
			infos = append(infos, &clone)
		}
	}

	return infos, nil
}

func (meetings *fakeMeetings) Save(_ context.Context, meeting *domain.Meeting) error {
	clone := *meeting
	meetings.pending[meeting.ID] = &clone

	return nil
}

func (meetings *fakeMeetings) Delete(_ context.Context, id domain.MeetingID) error {
	delete(meetings.pending, id)
	meetings.deleted[id] = true

	return nil
}

func (meetings *fakeMeetings) commit() {
	for id, meeting := range meetings.pending {
		meetings.byID[id] = meeting
	}

	for id := range meetings.deleted {
		delete(meetings.byID, id)
	}

	meetings.pending = make(map[domain.MeetingID]*domain.Meeting)
	meetings.deleted = make(map[domain.MeetingID]bool)
}

func (meetings *fakeMeetings) rollback() {
	meetings.pending = make(map[domain.MeetingID]*domain.Meeting)
	meetings.deleted = make(map[domain.MeetingID]bool)
}

type fakeUploads struct {
	byID    map[domain.UploadID]*domain.ObjectUpload
	pending map[domain.UploadID]*domain.ObjectUpload
}

func newFakeUploads() *fakeUploads {
	return &fakeUploads{
		byID:    make(map[domain.UploadID]*domain.ObjectUpload),
		pending: make(map[domain.UploadID]*domain.ObjectUpload),
	}
}

func (uploads *fakeUploads) Add(_ context.Context, upload *domain.ObjectUpload) error {
	clone := *upload
	uploads.pending[upload.ID] = &clone

	return nil
}

func (uploads *fakeUploads) Get(
	_ context.Context,
	id domain.UploadID,
) (*domain.ObjectUpload, error) {
	upload, ok := uploads.pending[id]

	if !ok {
		upload, ok = uploads.byID[id]
	}

	if !ok {
		return nil, interfaces.ErrNotFound
	}

	clone := *upload

	return &clone, nil
}

func (uploads *fakeUploads) Save(_ context.Context, upload *domain.ObjectUpload) error {
	clone := *upload
	uploads.pending[upload.ID] = &clone

	return nil
}

func (uploads *fakeUploads) ListPendingBefore(
	_ context.Context,
	before time.Time,
) ([]*domain.ObjectUpload, error) {
	var result []*domain.ObjectUpload

	for _, upload := range uploads.byID {
		if upload.Status != domain.UploadPending {
			continue
		}

		if upload.CreatedAt.IsZero() || !upload.CreatedAt.Before(before) {
			continue
		}

		clone := *upload
		result = append(result, &clone)
	}

	return result, nil
}

func (uploads *fakeUploads) Delete(_ context.Context, id domain.UploadID) error {
	// the orphan cleanup use case deletes outside of a transaction,
	// so the deletion applies immediately
	delete(uploads.pending, id)
	delete(uploads.byID, id)

	return nil
}

func (uploads *fakeUploads) commit() {
	for id, upload := range uploads.pending {
		uploads.byID[id] = upload
	}

	uploads.pending = make(map[domain.UploadID]*domain.ObjectUpload)
}

func (uploads *fakeUploads) rollback() {
	uploads.pending = make(map[domain.UploadID]*domain.ObjectUpload)
}

type fakeBackground struct {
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

	return nil
}

// fakeUow executes transactions immediately against the shared stores.
// Failing runs return txErr without touching the stores, which is
// enough to emulate a rollback for the usecase tests.
type fakeUow struct {
	uploads    *fakeUploads
	meetings   *fakeMeetings
	background *fakeBackground

	failOn int // 1-based RunInTx call to fail; 0 = never
	txErr  error

	runs int
}

func newFakeUow() *fakeUow {
	return &fakeUow{
		uploads:    newFakeUploads(),
		meetings:   newFakeMeetings(),
		background: &fakeBackground{},
	}
}

func (uow *fakeUow) RunInTx(
	_ context.Context,
	fn func(interfaces.Transactional) error,
) error {
	uow.runs++

	if uow.failOn == uow.runs {
		return uow.txErr
	}

	err := fn(interfaces.Transactional{
		Uploads:    uow.uploads,
		Meetings:   uow.meetings,
		Background: uow.background,
	})

	if err == nil {
		uow.uploads.commit()
		uow.meetings.commit()
	} else {
		uow.uploads.rollback()
		uow.meetings.rollback()
	}

	return err
}

type fakeObjects struct {
	uploadErr error
	deleteErr error

	// deleteErrFor emulates a permanent failure on a single object
	// while the storage is otherwise healthy
	deleteErrFor map[domain.ObjectKey]error

	objects map[domain.ObjectKey][]byte

	deleted []domain.ObjectKey
}

func newFakeObjects() *fakeObjects {
	return &fakeObjects{
		deleteErrFor: make(map[domain.ObjectKey]error),
		objects:      make(map[domain.ObjectKey][]byte),
	}
}

func (storage *fakeObjects) Upload(
	_ context.Context,
	params *dto.ObjectUploadParams,
) (*dto.ObjectUploadResult, error) {
	if storage.uploadErr != nil {
		return nil, storage.uploadErr
	}

	storage.objects[params.Key] = []byte{}

	return &dto.ObjectUploadResult{Key: params.Key}, nil
}

func (storage *fakeObjects) Download(
	_ context.Context,
	params *dto.ObjectDownloadParams,
) (*dto.ObjectDownloadResult, error) {
	content, ok := storage.objects[params.Key]

	if !ok {
		return nil, interfaces.ErrNotFound
	}

	return &dto.ObjectDownloadResult{
		Body: &nopReadCloser{reader: strings.NewReader(string(content))},
	}, nil
}

func (storage *fakeObjects) Delete(_ context.Context, key domain.ObjectKey) error {
	if err, ok := storage.deleteErrFor[key]; ok {
		return err
	}

	if storage.deleteErr != nil {
		return storage.deleteErr
	}

	if _, ok := storage.objects[key]; !ok {
		return interfaces.ErrNotFound
	}

	delete(storage.objects, key)
	storage.deleted = append(storage.deleted, key)

	return nil
}

// fakeObjectRows emulates the orphan object rows query: `referenced`
// holds the keys the fake meeting attachments still point to.
type fakeObjectRows struct {
	rows       map[domain.ObjectKey]time.Time
	referenced map[domain.ObjectKey]bool

	listErr   error
	deleteErr error

	deleted []domain.ObjectKey
}

func newFakeObjectRows() *fakeObjectRows {
	return &fakeObjectRows{
		rows:       make(map[domain.ObjectKey]time.Time),
		referenced: make(map[domain.ObjectKey]bool),
	}
}

func (rows *fakeObjectRows) ListOrphanBefore(
	_ context.Context,
	before time.Time,
) ([]domain.ObjectKey, error) {
	if rows.listErr != nil {
		return nil, rows.listErr
	}

	var result []domain.ObjectKey

	for key, createdAt := range rows.rows {
		if rows.referenced[key] {
			continue
		}

		if createdAt.IsZero() || !createdAt.Before(before) {
			continue
		}

		result = append(result, key)
	}

	return result, nil
}

func (rows *fakeObjectRows) Delete(_ context.Context, key domain.ObjectKey) error {
	if rows.deleteErr != nil {
		return rows.deleteErr
	}

	delete(rows.rows, key)
	rows.deleted = append(rows.deleted, key)

	return nil
}

type nopReadCloser struct {
	reader interface{ Read([]byte) (int, error) }
}

func (closer *nopReadCloser) Read(p []byte) (int, error) {
	return closer.reader.Read(p)
}

func (closer *nopReadCloser) Close() error { return nil }

type fakeSearch struct {
	err error

	matches []dto.Match

	lastQuery  string
	lastReader string
}

func (search *fakeSearch) Find(
	_ context.Context,
	content io.Reader,
	query string,
) ([]dto.Match, error) {
	if search.err != nil {
		return nil, search.err
	}

	search.lastQuery = query

	data, _ := io.ReadAll(content)
	search.lastReader = string(data)

	return search.matches, nil
}

type fakeAgent struct {
	err error

	answer string

	lastQuestion string
	calls        int
}

func (agent *fakeAgent) Chat(
	_ context.Context,
	_ domain.UserID,
	_ domain.MeetingID,
	question string,
) (string, error) {
	agent.calls++
	agent.lastQuestion = question

	if agent.err != nil {
		return "", agent.err
	}

	return agent.answer, nil
}
