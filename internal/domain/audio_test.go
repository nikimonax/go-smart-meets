package domain

import "testing"

func TestIsSupportedAudioContentType(t *testing.T) {
	t.Parallel()

	for _, contentType := range []string{
		"audio/mpeg",
		"audio/mp3",
		"audio/mp4",
		"audio/x-m4a",
		"audio/wav",
		"audio/x-wav",
		"audio/flac",
		"audio/ogg",
		"audio/webm",
		"video/webm", // audio-only webm is often declared this way
		"audio/aac",
		"AUDIO/MP3",        // case-insensitive
		"audio/wav; foo=1", // parameters are ignored
	} {
		if !IsSupportedAudioContentType(contentType) {
			t.Errorf("IsSupportedAudioContentType(%q) = false, want true", contentType)
		}
	}

	for _, contentType := range []string{
		"",
		"garbage",
		"video/mp4",
		"text/plain",
		"audio/unsupported",
	} {
		if IsSupportedAudioContentType(contentType) {
			t.Errorf("IsSupportedAudioContentType(%q) = true, want false", contentType)
		}
	}
}
