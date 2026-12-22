package search_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/impl/search"
)

func TestGrepSearchStrategyFind(t *testing.T) {
	t.Parallel()

	strategy := search.NewGrepSearchStrategy()

	content := strings.NewReader(
		"alpha beta gamma\nnothing here\nbeta again beta\n",
	)

	matches, err := strategy.Find(t.Context(), content, "beta")

	require.NoError(t, err)
	require.Len(t, matches, 2)

	assert.Equal(t, 1, matches[0].LineNumber)
	assert.Equal(t, "alpha beta gamma", matches[0].Snippet)
	assert.Equal(t, []dto.Span{{Start: 6, End: 10}}, matches[0].Spans)

	assert.Equal(t, 3, matches[1].LineNumber)
	assert.Equal(t, "beta again beta", matches[1].Snippet)
	assert.InDelta(t, 1, matches[1].Score, 0.001)

	// both occurrences on the line get their own span
	assert.Equal(t, []dto.Span{
		{Start: 0, End: 4},
		{Start: 11, End: 15},
	}, matches[1].Spans)
}

func TestGrepSearchStrategyUnicodeSpans(t *testing.T) {
	t.Parallel()

	strategy := search.NewGrepSearchStrategy()

	matches, err := strategy.Find(
		t.Context(),
		strings.NewReader("привет мир и привет"),
		"мир",
	)

	require.NoError(t, err)
	require.Len(t, matches, 1)

	// spans are byte offsets: "привет " is 13 bytes (6 Cyrillic letters + space, 2 bytes each),
	// "мир" is 6 bytes
	assert.Equal(t, []dto.Span{{Start: 13, End: 19}}, matches[0].Spans)
}

func TestGrepSearchStrategyNoMatches(t *testing.T) {
	t.Parallel()

	strategy := search.NewGrepSearchStrategy()

	matches, err := strategy.Find(
		t.Context(),
		strings.NewReader("some content\n"),
		"absent",
	)

	require.NoError(t, err)
	assert.Empty(t, matches)
}

func TestGrepSearchStrategyEmptyQuery(t *testing.T) {
	t.Parallel()

	strategy := search.NewGrepSearchStrategy()

	matches, err := strategy.Find(
		t.Context(),
		strings.NewReader("some content\n"),
		"",
	)

	require.NoError(t, err)
	assert.Empty(t, matches)
}

func TestGrepSearchStrategyLongLines(t *testing.T) {
	t.Parallel()

	strategy := search.NewGrepSearchStrategy()

	// A summary is a single-line JSON document; make sure a line well
	// above the default 64KB scanner limit does not fail the search.
	prefix := strings.Repeat("x", 200*1024)
	longLine := `{"summary":"` + prefix + ` needle ","meta":1}`

	content := strings.NewReader("short line\n" + longLine + "\nneedle tail\n")

	matches, err := strategy.Find(t.Context(), content, "needle")

	require.NoError(t, err)
	require.Len(t, matches, 2)

	assert.Equal(t, 2, matches[0].LineNumber)
	assert.Equal(t, longLine, matches[0].Snippet)

	assert.Equal(t, 3, matches[1].LineNumber)
}

func TestGrepSearchStrategyContextCanceled(t *testing.T) {
	t.Parallel()

	strategy := search.NewGrepSearchStrategy()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// The endless reader would keep Scan busy forever; the strategy
	// must notice the canceled context instead of scanning on.
	matches, err := strategy.Find(ctx, endlessReader{}, "needle")

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, matches)
}

// endlessReader never returns EOF; it serves the same line forever.
type endlessReader struct{}

func (endlessReader) Read(p []byte) (int, error) {
	return copy(p, "line without needle\n"), nil
}
