package service

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase/helper"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

// mapUseCaseError converts the errors the application layer is
// expected to return into gRPC status codes. Unrecognized errors are
// mapped to a generic Internal status, so their messages (which may
// contain internal details) never reach the client.
func mapUseCaseError(err error) error {
	switch {
	case err == nil:
		return nil

	// Unauthenticated.
	case errors.Is(err, ErrUnauthenticated),
		errors.Is(err, usecase.ErrInvalidCredentials),
		errors.Is(err, usecase.ErrInvalidRefreshToken):
		return status.Error(codes.Unauthenticated, err.Error())

	// NotFound.
	case errors.Is(err, interfaces.ErrNotFound),
		errors.Is(err, usecase.ErrNoAttachment):
		return status.Error(codes.NotFound, err.Error())

	// FailedPrecondition: the request is valid, but the meeting
	// has not been processed to the required state yet.
	case errors.Is(err, usecase.ErrNoAudio),
		errors.Is(err, usecase.ErrNoTranscription),
		errors.Is(err, domain.ErrMeetingNotFailed),
		errors.Is(err, domain.ErrMeetingProcessing):
		return status.Error(codes.FailedPrecondition, err.Error())

	// ResourceExhausted: the upload is larger than the configured limit.
	case errors.Is(err, helper.ErrUploadTooLarge):
		return status.Error(codes.ResourceExhausted, err.Error())

	// InvalidArgument.
	case errors.Is(err, usecase.ErrWeakPassword),
		errors.Is(err, usecase.ErrEmptyQuestion),
		errors.Is(err, usecase.ErrEmptyQuery),
		errors.Is(err, helper.ErrChecksumMismatch),
		errors.Is(err, helper.ErrInvalidContentType),
		errors.Is(err, helper.ErrUnsupportedAudioContentType),
		errors.Is(err, helper.ErrContentTypeMismatch):
		return status.Error(codes.InvalidArgument, err.Error())

	// AlreadyExists.
	case errors.Is(err, interfaces.ErrAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())

	// The client went away or gave up: map the context errors to their
	// gRPC counterparts instead of Internal.
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, err.Error())
	}

	// Unrecognized errors (e.g. from the database, object storage or the
	// LLM/whisper backends) may contain internal details in their
	// message: log the original and send only a generic Internal error
	// to the client.
	slog.Error("unmapped internal error", "error", err)

	return status.Error(codes.Internal, "internal server error")
}
