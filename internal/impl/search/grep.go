package search

import (
	"bufio"
	"context"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
)

const (
	initialScanBufferSize = 64 * 1024
	maxScanBufferSize     = 10 * 1024 * 1024
)

type GrepSearchStrategy struct{}

func NewGrepSearchStrategy() *GrepSearchStrategy {
	return &GrepSearchStrategy{}
}

func (strategy *GrepSearchStrategy) Find(
	ctx context.Context,
	content io.Reader,
	query string,
) ([]dto.Match, error) {
	if query == "" {
		return nil, nil
	}

	var matches []dto.Match

	scanner := bufio.NewScanner(content)
	scanner.Buffer(make([]byte, 0, initialScanBufferSize), maxScanBufferSize)

	lineNumber := 0

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		lineNumber++

		line := scanner.Text()

		spans := occurrences(line, query)

		if len(spans) == 0 {
			continue
		}

		matches = append(matches, dto.Match{
			LineNumber: lineNumber,
			Snippet:    line,
			Score:      1,
			Spans:      spans,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return matches, nil
}

func occurrences(line, query string) []dto.Span {
	var spans []dto.Span

	rest := line

	for {
		index := strings.Index(rest, query)

		if index < 0 {
			break
		}

		start := len(line) - len(rest) + index

		spans = append(spans, dto.Span{
			Start: utf8.RuneCountInString(line[:start]),
			End:   utf8.RuneCountInString(line[:start+len(query)]),
		})

		rest = rest[index+len(query):]
	}

	return spans
}
