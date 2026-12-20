package transcript

import (
	"log/slog"
	"net/http"
	"time"
)

type LoggingTransport struct {
	base   http.RoundTripper
	logger *slog.Logger
}

func NewLoggingTransport(logger *slog.Logger, base http.RoundTripper) *LoggingTransport {
	if base == nil {
		base = http.DefaultTransport
	}

	return &LoggingTransport{
		base:   base,
		logger: logger,
	}
}

// RoundTrip implements [http.RoundTripper].
func (t *LoggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()

	resp, err := t.base.RoundTrip(req)

	attrs := []any{
		"method", req.Method,
		"url", req.URL.String(),
		"duration", time.Since(start),
	}

	level := slog.LevelInfo

	switch {
	case err != nil:
		attrs = append(attrs, "error", err)
		level = slog.LevelError
	case resp.StatusCode >= 500:
		attrs = append(attrs, "status", resp.Status)
		level = slog.LevelError
	case resp.StatusCode >= 400:
		attrs = append(attrs, "status", resp.Status)
		level = slog.LevelWarn
	default:
		attrs = append(attrs, "status", resp.Status)
	}

	t.logger.Log(req.Context(), level, "whisper request", attrs...)

	return resp, err
}

var _ http.RoundTripper = (*LoggingTransport)(nil)
