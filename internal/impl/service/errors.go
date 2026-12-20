package service

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase/helper"
)

// mapUseCaseError converts the errors the application layer is
// expected to return into gRPC status codes. Unexpected errors are
// returned unchanged, so the gRPC server reports them as Internal.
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
		errors.Is(err, usecase.ErrNoTranscription):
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
	}

	return err
}
