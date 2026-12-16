package interfaces

import (
	"context"
	"io"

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
	Download(
		ctx context.Context,
		params *dto.ObjectDownloadParams,
	) (*dto.ObjectDownloadResult, error)
	// Delete(ctx context.Context, url domain.FileURL) error
}

type UserRepository interface {
	Add(ctx context.Context, user *domain.User) error
	Get(ctx context.Context, id domain.UserID) (*domain.User, error)
}

type UploadRepository interface {
	Add(ctx context.Context, upload *domain.ObjectUpload) error
	Get(ctx context.Context, id domain.UploadID) (*domain.ObjectUpload, error)
	Save(ctx context.Context, upload *domain.ObjectUpload) error
}

type MeetingRepository interface {
	Add(ctx context.Context, meeting *domain.Meeting) error
	Get(ctx context.Context, id domain.MeetingID) (*domain.Meeting, error)
	List(ctx context.Context, userID domain.UserID) ([]*domain.MeetingInfo, error)
	Save(ctx context.Context, meeting *domain.Meeting) error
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
