package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase/helper"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

func TestMapUseCaseError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{"nil", nil, codes.OK},
		{"unauthenticated", ErrUnauthenticated, codes.Unauthenticated},
		{"invalid credentials", usecase.ErrInvalidCredentials, codes.Unauthenticated},
		{"invalid refresh token", usecase.ErrInvalidRefreshToken, codes.Unauthenticated},
		{"not found", interfaces.ErrNotFound, codes.NotFound},
		{"no attachment", usecase.ErrNoAttachment, codes.NotFound},
		{"no audio", usecase.ErrNoAudio, codes.FailedPrecondition},
		{"no transcription", usecase.ErrNoTranscription, codes.FailedPrecondition},
		{"meeting not failed", domain.ErrMeetingNotFailed, codes.FailedPrecondition},
		{"meeting processing", domain.ErrMeetingProcessing, codes.FailedPrecondition},
		{"upload too large", helper.ErrUploadTooLarge, codes.ResourceExhausted},
		{"weak password", usecase.ErrWeakPassword, codes.InvalidArgument},
		{"empty question", usecase.ErrEmptyQuestion, codes.InvalidArgument},
		{"empty query", usecase.ErrEmptyQuery, codes.InvalidArgument},
		{"checksum mismatch", helper.ErrChecksumMismatch, codes.InvalidArgument},
		{"invalid content type", helper.ErrInvalidContentType, codes.InvalidArgument},
		{
			"unsupported audio content type",
			helper.ErrUnsupportedAudioContentType,
			codes.InvalidArgument,
		},
		{"content type mismatch", helper.ErrContentTypeMismatch, codes.InvalidArgument},
		{"already exists", interfaces.ErrAlreadyExists, codes.AlreadyExists},
		{"context canceled", context.Canceled, codes.Canceled},
		{"deadline exceeded", context.DeadlineExceeded, codes.DeadlineExceeded},
		{
			"wrapped mapped error",
			fmt.Errorf("upload: %w", helper.ErrUploadTooLarge),
			codes.ResourceExhausted,
		},
		{"unmapped", errors.New("database is down"), codes.Internal},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := mapUseCaseError(test.err)

			assert.Equal(t, test.code, status.Code(err))

			if test.code == codes.OK {
				assert.NoError(t, err)
				return
			}

			message := status.Convert(err).Message()

			if test.code == codes.Internal {
				// internal details must never reach the client
				assert.Equal(t, "internal server error", message)
				assert.NotContains(t, message, "database")

				return
			}

			assert.Contains(t, message, test.err.Error())
		})
	}
}
