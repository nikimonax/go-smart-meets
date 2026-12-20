package search_test

import (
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

	// spans count runes, not bytes
	assert.Equal(t, []dto.Span{{Start: 7, End: 10}}, matches[0].Spans)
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
