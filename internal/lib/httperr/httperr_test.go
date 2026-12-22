package httperr_test

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikimonax/go-smart-meets/internal/lib/httperr"
)

func TestHTTPErrorWithoutBody(t *testing.T) {
	t.Parallel()

	err := httperr.New(502, httperr.WithStatus("502 Bad Gateway"))

	assert.Equal(t, 502, err.StatusCode)
	assert.Equal(t, "http error 502 Bad Gateway", err.Error())
}

func TestHTTPErrorWithBody(t *testing.T) {
	t.Parallel()

	err := httperr.New(
		500,
		httperr.WithStatus("500 Internal Server Error"),
		httperr.WithBody(io.NopCloser(strings.NewReader(`{"error":"boom"}`))),
	)

	assert.Equal(t, `http error 500 Internal Server Error: {"error":"boom"}`, err.Error())
}

func TestHTTPErrorBodyIsTruncated(t *testing.T) {
	t.Parallel()

	body := strings.Repeat("a", httperr.MaxErrMessageSize+128)

	err := httperr.New(500, httperr.WithBody(io.NopCloser(strings.NewReader(body))))

	require.Len(t, err.Body, httperr.MaxErrMessageSize)
	assert.Equal(t, strings.Repeat("a", httperr.MaxErrMessageSize), string(err.Body))
}
