package interfaces

import (
	"context"
	"io"
	"time"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type PasswordSecurity interface {
	CheckStrength(password string) error
	CalculateHash(password string) (string, error)
	Verify(password, passwordHash string) (bool, error)
}

type TranscriptionClient interface {
	Transcribe(ctx context.Context, audio io.Reader) (io.ReadCloser, error)
}

type SummaryClient interface {
	Summary(ctx context.Context, text io.Reader) (io.ReadCloser, error)
}

type MeetingAgentClient interface {
	Chat(
		ctx context.Context,
		userID domain.UserID,
		meetingID domain.MeetingID,
		question string,
	) (string, error)
}

type SearchStrategy interface {
	Find(
		ctx context.Context,
		content io.Reader,
		query string,
	) ([]dto.Match, error)
}

type ObjectStorage interface {
	Upload(
		ctx context.Context,
		params *dto.ObjectUploadParams,
	) (*dto.ObjectUploadResult, error)
	// Download returns [ErrNotFound] if the object does not exist.
	Download(
		ctx context.Context,
		params *dto.ObjectDownloadParams,
	) (*dto.ObjectDownloadResult, error)
	// Delete removes the object from the bucket.
	// Delete returns [ErrNotFound] if the object does not exist.
	Delete(ctx context.Context, key domain.ObjectKey) error
}

// ContentTypeDetector inspects a content stream and detects the type
// of its content, e.g. by looking for magic number signatures in the
// leading bytes of the stream.
type ContentTypeDetector interface {
	// Detect reads the leading bytes from the reader and returns the
	// detected content type along with a reader yielding the full
	// content: the bytes consumed during the detection are put back in
	// front of the stream, so the whole content stays readable.
	Detect(reader io.Reader) (contentType string, content io.Reader, err error)
	// Match reports whether the detected content type matches the
	// declared one. The comparison ignores optional MIME parameters and
	// accounts for common MIME type aliases (e.g. an audio-only webm
	// stream can be declared both as audio/webm and video/webm).
	Match(detected, declared string) bool
}

// TokenIssuer issues access and refresh tokens for a user.
type TokenIssuer interface {
	// Issue returns a fresh pair of access and refresh tokens for the user.
	Issue(ctx context.Context, userID domain.UserID) (dto.TokenPair, error)
	// VerifyAccessToken validates the access token and returns its subject (user ID).
	VerifyAccessToken(ctx context.Context, token string) (domain.UserID, error)
	// RefreshTokenTTL returns how long refresh tokens issued by this issuer live.
	RefreshTokenTTL() time.Duration
}

// RefreshTokenStore persists refresh tokens (e.g. in Redis).
type RefreshTokenStore interface {
	// Save stores the refresh token for the user with the given TTL.
	Save(ctx context.Context, token string, userID domain.UserID, ttl time.Duration) error
	// Get returns the user ID the refresh token was issued for.
	Get(ctx context.Context, token string) (domain.UserID, error)
	// Take atomically reads and revokes the refresh token, returning the user
	// ID it was issued for. It returns [ErrNotFound] if the token does not
	// exist, so a token can be consumed at most once even under concurrent use.
	Take(ctx context.Context, token string) (domain.UserID, error)
	// Delete revokes the refresh token (e.g. after it has been used or on logout).
	Delete(ctx context.Context, token string) error
}

type UserRepository interface {
	// Add returns [ErrAlreadyExists] if the username is already taken.
	Add(ctx context.Context, user *domain.User) error
	// Get returns [ErrNotFound] if the user does not exist.
	Get(ctx context.Context, id domain.UserID) (*domain.User, error)
	// GetByUsername returns [ErrNotFound] if the user does not exist.
	GetByUsername(ctx context.Context, username string) (*domain.User, error)
}

type UploadRepository interface {
	Add(ctx context.Context, upload *domain.ObjectUpload) error
	// Get returns [ErrNotFound] if the upload does not exist.
	Get(ctx context.Context, id domain.UploadID) (*domain.ObjectUpload, error)
	Save(ctx context.Context, upload *domain.ObjectUpload) error
	// ListPendingBefore returns uploads still in the pending state,
	// created before the given time.
	ListPendingBefore(ctx context.Context, before time.Time) ([]*domain.ObjectUpload, error)
	// Delete removes the upload row.
	Delete(ctx context.Context, id domain.UploadID) error
}

type ObjectRepository interface {
	// ListOrphanBefore returns keys of object rows created before the
	// given time that are no longer referenced by any meeting
	// attachment.
	ListOrphanBefore(ctx context.Context, before time.Time) ([]domain.ObjectKey, error)
	// Delete removes the object row.
	Delete(ctx context.Context, key domain.ObjectKey) error
}

type MeetingRepository interface {
	Add(ctx context.Context, meeting *domain.Meeting) error
	// Get returns [ErrNotFound] if the meeting does not exist.
	Get(ctx context.Context, id domain.MeetingID) (*domain.Meeting, error)
	// GetForUser returns the meeting only if it belongs to the user.
	// It returns [ErrNotFound] if the meeting does not exist or
	// was created by another user.
	GetForUser(
		ctx context.Context,
		id domain.MeetingID,
		userID domain.UserID,
	) (*domain.Meeting, error)
	List(ctx context.Context, userID domain.UserID) ([]*domain.MeetingInfo, error)
	Save(ctx context.Context, meeting *domain.Meeting) error
	// Delete removes the meeting row; its attachments are removed by
	// the database cascade. The objects they pointed to become orphans:
	// they are removed from the database and the storage later by the
	// orphan cleanup job.
	Delete(ctx context.Context, id domain.MeetingID) error
}

type Background interface {
	SubmitMeetingProcess(ctx context.Context, id domain.MeetingID) error
}

type Transactional struct {
	Uploads  UploadRepository
	Meetings MeetingRepository

	Background Background
}

type UnitOfWork interface {
	RunInTx(ctx context.Context, tr func(Transactional) error) error
}
