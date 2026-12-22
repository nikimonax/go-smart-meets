package domain

import (
	"mime"
	"slices"
	"strings"
)

var SupportedAudioContentTypes = []string{
	"audio/mpeg", // mp3
	"audio/x-mpeg",
	"audio/mp3",
	"audio/mp4", // aac in an mp4 container
	"audio/x-mp4a",
	"audio/x-m4a", // m4a
	"audio/wav",   // wav, with its common aliases
	"audio/x-wav",
	"audio/wave",
	"audio/vnd.wave",
	"audio/flac",
	"audio/ogg",  // ogg container: vorbis, opus, flac
	"audio/webm", // webm container, also declared as video/webm
	"video/webm",
	"audio/aac",
}

func IsSupportedAudioContentType(contentType string) bool {
	base, _, err := mime.ParseMediaType(contentType)

	if err != nil {
		return false
	}

	return slices.Contains(SupportedAudioContentTypes, strings.ToLower(base))
}
