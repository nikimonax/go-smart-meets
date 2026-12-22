package object

import (
	"errors"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"

	"github.com/aws/smithy-go"
)

// mapError maps AWS S3 API errors onto the [interfaces] domain errors:
// a missing object or bucket becomes [interfaces.ErrNotFound], any
// other error is returned unchanged.
func mapError(err error) error {
	if apiErr, ok := errors.AsType[smithy.APIError](err); ok &&
		(apiErr.ErrorCode() == "NoSuchKey" || apiErr.ErrorCode() == "NotFound") {
		return interfaces.ErrNotFound
	}

	return err
}
