//go:build integration

// Integration tests for the pgx repositories: they run the real schema
// migrations against a real postgres container and exercise the
// repositories through their [interfaces] contracts.

package repository_test

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"uuid"

	"slices"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/database"
	"github.com/nikimonax/go-smart-meets/internal/impl/repository"
)

var (
	dbOnce  sync.Once
	testDB  *pgxpool.Pool
	dbError error
)

// newDB lazily starts a shared postgres container, applies the repository
// schema migrations and hands out a connection pool.
func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	testcontainers.SkipIfProviderIsNotHealthy(t)

	dbOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		container, err := testcontainers.GenericContainer(
			ctx,
			testcontainers.GenericContainerRequest{
				ContainerRequest: testcontainers.ContainerRequest{
					Image:        "postgres:18",
					ExposedPorts: []string{"5432/tcp"},
					Env: map[string]string{
						"POSTGRES_USER":     "postgres",
						"POSTGRES_PASSWORD": "postgres",
						"POSTGRES_DB":       "postgres",
					},
					WaitingFor: wait.ForListeningPort("5432/tcp"),
				},
				Started: true,
			},
		)
		if err != nil {
			dbError = fmt.Errorf("start postgres container: %w", err)
			return
		}

		host, err := container.Host(ctx)
		if err != nil {
			dbError = fmt.Errorf("postgres host: %w", err)
			return
		}

		port, err := container.MappedPort(ctx, "5432/tcp")
		if err != nil {
			dbError = fmt.Errorf("postgres port: %w", err)
			return
		}

		dsn := fmt.Sprintf(
			"postgres://postgres:postgres@%s:%s/postgres?sslmode=disable",
			host, port.Port(),
		)

		pool, err := database.NewPool(dsn)
		if err != nil {
			dbError = fmt.Errorf("create pool: %w", err)
			return
		}

		// postgres reports the listening port before it accepts queries
		if err := waitUntilReady(ctx, pool); err != nil {
			dbError = fmt.Errorf("postgres ready: %w", err)
			return
		}

		if err := database.Migrate(ctx, pool); err != nil {
			dbError = fmt.Errorf("apply migrations: %w", err)
			return
		}

		testDB = pool
	})

	if dbError != nil {
		t.Fatalf("postgres setup failed: %v", dbError)
	}

	return testDB
}

// waitUntilReady retries pgx connect, since postgres reports its listening
// port before it is able to answer queries.
func waitUntilReady(ctx context.Context, pool *pgxpool.Pool) error {
	for {
		if err := pool.Ping(ctx); err == nil {
			return nil
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}

		time.Sleep(500 * time.Millisecond)
	}
}

// objectsWithKey returns the number of object rows with the given key, so
// the tests can assert on the orphan-cleanup behaviour.
func objectsWithKey(t *testing.T, ctx context.Context, key domain.ObjectKey) int64 {
	t.Helper()

	var count int64

	err := testDB.QueryRow(
		ctx, "SELECT count(*) FROM objects WHERE key = $1", string(key),
	).Scan(&count)

	require.NoError(t, err, "count objects")

	return count
}

// newUser is a helper to satisfy the users FK used across the tests.
func newUser(t *testing.T, ctx context.Context, repo *repository.PgxUserRepository) *domain.User {
	t.Helper()

	user := domain.NewUser("user-"+uuid.New().String(), "hash")
	require.NoError(t, repo.Add(ctx, user), "add user")

	return user
}

func TestPgxUserRepository(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)

	repo := repository.NewPgxUserRepository(db)

	user := domain.NewUser("walrus-"+uuid.New().String(), "hash")
	require.NoError(t, repo.Add(ctx, user), "add")

	// unique usernames
	duplicate := domain.NewUser(user.Usename, "other-hash")
	assert.ErrorIs(t, repo.Add(ctx, duplicate), interfaces.ErrAlreadyExists)

	got, err := repo.Get(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, user.ID, got.ID)
	assert.Equal(t, user.Usename, got.Usename)
	assert.Equal(t, user.PasswordHash, got.PasswordHash)

	_, err = repo.Get(ctx, domain.NewUserID())
	assert.ErrorIs(t, err, interfaces.ErrNotFound)

	got, err = repo.GetByUsername(ctx, user.Usename)
	require.NoError(t, err)
	assert.Equal(t, user.ID, got.ID)
	assert.Equal(t, user.Usename, got.Usename)

	_, err = repo.GetByUsername(ctx, "no-such-username")
	assert.ErrorIs(t, err, interfaces.ErrNotFound)
}

func TestPgxUploadRepository(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)

	users := repository.NewPgxUserRepository(db)
	uploads := repository.NewPgxUploadRepository(db)

	owner := newUser(t, ctx, users)

	// an anonymous upload is allowed (created_by is nullable)
	anonymous := domain.NewObjectUpload(domain.NewAttachmentKey())
	require.NoError(t, uploads.Add(ctx, anonymous))

	owned := domain.NewUserObjectUpload(domain.NewAttachmentKey(), owner.ID)
	require.NoError(t, uploads.Add(ctx, owned))

	// duplicate object keys are rejected
	//
	// NB: keep `owned` untouched here, the original key is needed below;
	// a dedicated upload for the duplicate is inserted further down
	duplicateKey := domain.NewObjectUpload(anonymous.Key)
	duplicateKey.ID = domain.NewUploadID()
	assert.ErrorIs(t, uploads.Add(ctx, duplicateKey), interfaces.ErrAlreadyExists)

	got, err := uploads.Get(ctx, owned.ID)
	require.NoError(t, err)
	assert.Equal(t, owned.ID, got.ID)
	assert.Equal(t, owned.Key, got.Key)
	assert.Equal(t, domain.UploadPending, got.Status)
	require.NotNil(t, got.CreatedBy)
	assert.Equal(t, owner.ID, *got.CreatedBy)
	assert.WithinDuration(t, time.Now(), got.CreatedAt, time.Minute)

	// object_key is unique
	duplicate := domain.NewObjectUpload(anonymous.Key)
	duplicate.ID = domain.NewUploadID()
	assert.ErrorIs(t, uploads.Add(ctx, duplicate), interfaces.ErrAlreadyExists)

	_, err = uploads.Get(ctx, domain.NewUploadID())
	assert.ErrorIs(t, err, interfaces.ErrNotFound)

	// status transition
	require.NoError(t, owned.MarkCompleted())
	require.NoError(t, uploads.Save(ctx, owned))

	got, err = uploads.Get(ctx, owned.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.UploadCompleted, got.Status)

	// double completion is rejected by the domain entity
	assert.ErrorIs(t, owned.MarkCompleted(), domain.ErrUploadCompleted)

	// pending-before listing: nothing is older than an hour ago
	pending, err := uploads.ListPendingBefore(ctx, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	assert.Empty(t, pending)

	// all pending uploads, but no completed ones
	pending, err = uploads.ListPendingBefore(ctx, time.Now().Add(time.Hour))
	require.NoError(t, err)
	keys := make([]string, 0, len(pending))
	for _, upload := range pending {
		keys = append(keys, upload.Key)
	}
	assert.Contains(t, keys, anonymous.Key)
	assert.NotContains(t, keys, owned.Key) // owned is completed by now

	require.NoError(t, uploads.Delete(ctx, owned.ID))

	_, err = uploads.Get(ctx, owned.ID)
	assert.ErrorIs(t, err, interfaces.ErrNotFound)
}

func TestPgxMeetingRepository(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)

	logger := slog.New(slog.DiscardHandler)

	users := repository.NewPgxUserRepository(db)
	repo := repository.NewPgxMeetingRepository(logger, db)

	owner := newUser(t, ctx, users)

	audio := domain.ObjectMetadata{
		Key:         domain.NewAttachmentKey(),
		ContentType: "audio/mpeg",
		Size:        42,
		SHA256:      "0f4b2f5b4f2f4d5a5e1c1b1a1b1c1d1e1f2a3b4c5d6e7f8091a2b3c4d5e6f7081",
	}

	meeting := domain.NewMeeting(owner.ID)
	meeting.SetAudioMetadata(audio)
	require.NoError(t, repo.Add(ctx, meeting))

	got, err := repo.Get(ctx, meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, meeting.ID, got.ID)
	assert.Equal(t, meeting.Name, got.Name)
	assert.Equal(t, owner.ID, got.CreatedBy)
	assert.Equal(t, domain.MeetingStatus{
		State: domain.MeetingCreated,
		Step:  domain.MeetingProcessNoStep,
	}, got.Status)
	assert.WithinDuration(t, time.Now(), got.CreatedAt, time.Minute)

	metadata, ok := got.Attachments.Get(domain.AttachmentKindAudio)
	require.True(t, ok, "audio attachment persisted")
	assert.Equal(t, audio, metadata)

	// the meeting is owned by another user, but a user-specific lookup
	// with a foreign user misses
	_, err = repo.GetForUser(ctx, meeting.ID, domain.NewUserID())
	assert.ErrorIs(t, err, interfaces.ErrNotFound)

	got, err = repo.GetForUser(ctx, meeting.ID, owner.ID)
	require.NoError(t, err)
	assert.Equal(t, meeting.ID, got.ID)

	_, err = repo.Get(ctx, domain.NewMeetingID())
	assert.ErrorIs(t, err, interfaces.ErrNotFound)

	// the meeting shows up in the owner's list
	infos, err := repo.List(ctx, owner.ID)
	require.NoError(t, err)
	found := slices.IndexFunc(infos, func(info *domain.MeetingInfo) bool {
		return info.ID == meeting.ID
	})
	require.NotEqual(t, -1, found, "meeting in list")
	assert.Equal(t, meeting.Name, infos[found].Name)
	assert.Equal(t, owner.ID, infos[found].CreatedBy)
}

func TestPgxMeetingRepositorySave(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)

	logger := slog.New(slog.DiscardHandler)

	users := repository.NewPgxUserRepository(db)
	repo := repository.NewPgxMeetingRepository(logger, db)

	owner := newUser(t, ctx, users)

	audio := domain.ObjectMetadata{
		Key:         domain.NewAttachmentKey(),
		ContentType: "audio/mpeg",
		Size:        42,
		SHA256:      "0f4b2f5b4f2f4d5a5e1c1b1a1b1c1d1e1f2a3b4c5d6e7f8091a2b3c4d5e6f7081",
	}

	meeting := domain.NewMeeting(owner.ID)
	meeting.SetAudioMetadata(audio)
	require.NoError(t, repo.Add(ctx, meeting))

	// update status and name, attach a transcription
	meeting.Rename("Ежемесячная планёрка")
	meeting.StartProcess(domain.MeetingProcessTranscribeStep)
	require.NoError(t, repo.Save(ctx, meeting))

	transcription := domain.ObjectMetadata{
		Key:         domain.NewAttachmentKey(),
		ContentType: "application/json",
		Size:        7,
		SHA256:      "d1a2b3c4d5e6f70891a2b3c4d5e6f7081f2a3b4c5d6e7f8091a2b3c4d5e6f7082",
	}
	meeting.SetTranscriptionMetadata(transcription)
	meeting.CompleteProcess()
	require.NoError(t, repo.Save(ctx, meeting))

	got, err := repo.Get(ctx, meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.MeetingStatus{
		State: domain.MeetingCompleted,
		Step:  domain.MeetingProcessNoStep,
		// the attempt of the last completed process step is kept
		Attempt: 1,
	}, got.Status)
	assert.Equal(t, "Ежемесячная планёрка", got.Name)

	// both attachments survived the upsert
	metadata, ok := got.Attachments.Get(domain.AttachmentKindAudio)
	require.True(t, ok, "audio attachment kept")
	assert.Equal(t, audio, metadata)
	metadata, ok = got.Attachments.Get(domain.AttachmentKindTranscription)
	require.True(t, ok, "transcription attachment kept")
	assert.Equal(t, transcription, metadata)
}

func TestPgxMeetingRepositoryDelete(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)

	logger := slog.New(slog.DiscardHandler)

	users := repository.NewPgxUserRepository(db)
	repo := repository.NewPgxMeetingRepository(logger, db)
	objects := repository.NewPgxObjectRepository(db)

	owner := newUser(t, ctx, users)

	audio := domain.ObjectMetadata{
		Key:         domain.NewAttachmentKey(),
		ContentType: "audio/mpeg",
		Size:        42,
		SHA256:      "0f4b2f5b4f2f4d5a5e1c1b1a1b1c1d1e1f2a3b4c5d6e7f8091a2b3c4d5e6f7081",
	}

	first := domain.NewMeeting(owner.ID)
	first.SetAudioMetadata(audio)
	require.NoError(t, repo.Add(ctx, first))

	// the second meeting reuses the same object, so the object must not
	// be removed together with the first meeting
	second := domain.NewMeeting(owner.ID)
	second.SetAudioMetadata(audio)
	require.NoError(t, repo.Add(ctx, second))

	require.EqualValues(t, 1, objectsWithKey(t, ctx, audio.Key))

	// deleting a missing meeting is a no-op
	require.NoError(t, repo.Delete(ctx, domain.NewMeetingID()))

	require.NoError(t, repo.Delete(ctx, first.ID))

	_, err := repo.Get(ctx, first.ID)
	assert.ErrorIs(t, err, interfaces.ErrNotFound)

	// the object is still referenced by the second meeting
	assert.EqualValues(t, 1, objectsWithKey(t, ctx, audio.Key))

	got, err := repo.Get(ctx, second.ID)
	require.NoError(t, err)
	metadata, ok := got.Attachments.Get(domain.AttachmentKindAudio)
	require.True(t, ok, "attachment of surviving meeting")
	assert.Equal(t, audio, metadata)

	require.NoError(t, repo.Delete(ctx, second.ID))

	_, err = repo.Get(ctx, second.ID)
	assert.ErrorIs(t, err, interfaces.ErrNotFound)

	// no meeting references the object anymore: the object row becomes
	// an orphan and is cleaned up by the orphan cleanup job, not here
	assert.EqualValues(t, 1, objectsWithKey(t, ctx, audio.Key))

	orphans, err := objects.ListOrphanBefore(ctx, time.Now())
	require.NoError(t, err)
	assert.Contains(t, orphans, audio.Key)

	require.NoError(t, objects.Delete(ctx, audio.Key))
	assert.EqualValues(t, 0, objectsWithKey(t, ctx, audio.Key))
}

func TestPgxMeetingRepositoryAttachmentsOverwrite(t *testing.T) {
	ctx := context.Background()
	db := newDB(t)

	logger := slog.New(slog.DiscardHandler)

	users := repository.NewPgxUserRepository(db)
	repo := repository.NewPgxMeetingRepository(logger, db)

	owner := newUser(t, ctx, users)

	audio := domain.ObjectMetadata{
		Key:         domain.NewAttachmentKey(),
		ContentType: "audio/mpeg",
		Size:        42,
		SHA256:      "0f4b2f5b4f2f4d5a5e1c1b1a1b1c1d1e1f2a3b4c5d6e7f8091a2b3c4d5e6f7081",
	}

	meeting := domain.NewMeeting(owner.ID)
	meeting.SetAudioMetadata(audio)
	require.NoError(t, repo.Add(ctx, meeting))

	// one kind per meeting: saving the same kind again replaces the
	// attachment
	replacement := domain.ObjectMetadata{
		Key:         domain.NewAttachmentKey(),
		ContentType: "audio/ogg",
		Size:        1,
		SHA256:      "d1a2b3c4d5e6f70891a2b3c4d5e6f7081f2a3b4c5d6e7f8091a2b3c4d5e6f7082",
	}
	loaded, err := repo.Get(ctx, meeting.ID)
	require.NoError(t, err)
	loaded.SetAudioMetadata(replacement)
	require.NoError(t, repo.Save(ctx, loaded))

	got, err := repo.Get(ctx, meeting.ID)
	require.NoError(t, err)

	metadata, ok := got.Attachments.Get(domain.AttachmentKindAudio)
	require.True(t, ok)
	assert.Equal(t, replacement, metadata)

	// only one audio attachment row remains for the meeting; the
	// replaced object row becomes an orphan for the orphan cleanup job
	assert.EqualValues(t, 1, objectsWithKey(t, ctx, audio.Key))
	assert.EqualValues(t, 1, objectsWithKey(t, ctx, replacement.Key))

	objects := repository.NewPgxObjectRepository(db)

	orphans, err := objects.ListOrphanBefore(ctx, time.Now())
	require.NoError(t, err)
	assert.Contains(t, orphans, audio.Key)
	assert.NotContains(t, orphans, replacement.Key)
}
