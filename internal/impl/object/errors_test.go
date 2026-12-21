package object

import (
	"errors"
	"fmt"
	"testing"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"

	"github.com/aws/smithy-go"
)

func TestMapError(t *testing.T) {
	t.Parallel()

	var (
		accessDenied = &smithy.GenericAPIError{
			Code: "AccessDenied", Message: "access denied",
		}
		connectionReset = errors.New("connection reset")
	)

	tests := []struct {
		name string
		err  error
		want error
	}{
		{
			name: "a missing object maps to ErrNotFound",
			err: &smithy.GenericAPIError{
				Code: "NoSuchKey", Message: "the specified key does not exist",
			},
			want: interfaces.ErrNotFound,
		},
		{
			name: "a missing bucket maps to ErrNotFound",
			err: &smithy.GenericAPIError{
				Code: "NotFound", Message: "not found",
			},
			want: interfaces.ErrNotFound,
		},
		{
			name: "a wrapped error is unwrapped",
			err: fmt.Errorf(
				"upload: %w",
				&smithy.GenericAPIError{Code: "NoSuchKey", Message: "missing"},
			),
			want: interfaces.ErrNotFound,
		},
		{
			name: "other api errors pass through",
			err:  accessDenied,
			want: accessDenied,
		},
		{
			name: "unrelated errors pass through",
			err:  connectionReset,
			want: connectionReset,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := mapError(test.err); !errors.Is(got, test.want) {
				t.Errorf("mapError = %v, want %v", got, test.want)
			}
		})
	}
}
