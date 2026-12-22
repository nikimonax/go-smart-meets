package object

import (
	"crypto/sha256"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSizeReaderCountsBytes(t *testing.T) {
	t.Parallel()

	content := "0123456789"

	reader := &sizeReader{wrapped: strings.NewReader(content)}

	data, err := io.ReadAll(reader)

	require.NoError(t, err)
	assert.Equal(t, content, string(data))
	assert.Equal(t, int64(len(content)), reader.size)
}

func TestChecksumReaderHashesAndSums(t *testing.T) {
	t.Parallel()

	content := "hello checksum"

	reader := &checksumReader{
		wrapped: strings.NewReader(content),
		hash:    sha256.New(),
	}

	data, err := io.ReadAll(reader)

	require.NoError(t, err)
	assert.Equal(t, content, string(data))

	want := sha256.Sum256([]byte(content))
	assert.Equal(t, want[:], reader.Sum(nil))

	// Sum appends the digest to the given slice
	prefix := []byte{1, 2, 3}
	assert.Equal(t, append(prefix, want[:]...), reader.Sum(prefix))
}

func TestChecksumReaderPropagatesReadError(t *testing.T) {
	t.Parallel()

	readErr := errors.New("read failure")

	reader := &checksumReader{
		wrapped: io.MultiReader(strings.NewReader("ok"), errReader{readErr}),
		hash:    sha256.New(),
	}

	_, err := io.ReadAll(reader)

	require.ErrorIs(t, err, readErr)
}

type errReader struct{ err error }

func (reader errReader) Read([]byte) (int, error) {
	return 0, reader.err
}
