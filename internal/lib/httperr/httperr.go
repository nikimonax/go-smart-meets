package httperr

import (
	"fmt"
	"io"
)

const MaxErrMessageSize = 4096

type HTTPError struct {
	StatusCode int
	Status     string
	Body       []byte
}

// Error implements [error].
func (e *HTTPError) Error() string {
	if len(e.Body) > 0 {
		return fmt.Sprintf("http error %s: %s", e.Status, e.Body)
	}
	return fmt.Sprintf("http error %s", e.Status)
}

var _ error = (*HTTPError)(nil)

func New(code int, opts ...func(*HTTPError)) *HTTPError {
	e := &HTTPError{StatusCode: code}

	for _, opt := range opts {
		opt(e)
	}

	return e
}

func WithStatus(status string) func(*HTTPError) {
	return func(e *HTTPError) {
		e.Status = status
	}
}

func WithBody(body io.Reader) func(*HTTPError) {
	return func(e *HTTPError) {
		e.Body, _ = io.ReadAll(io.LimitReader(body, MaxErrMessageSize))
	}
}
