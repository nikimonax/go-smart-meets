package object

import (
	"bytes"
	"io"
	"mime"
	"slices"

	"github.com/gabriel-vasile/mimetype"
)

// MimetypeContentTypeDetector implements [interfaces.ContentTypeDetector]
// with magic number based detection provided by the mimetype package.
type MimetypeContentTypeDetector struct{}

// Detect implements [interfaces.ContentTypeDetector].
func (detector *MimetypeContentTypeDetector) Detect(
	reader io.Reader,
) (string, io.Reader, error) { // The detection consumes the leading bytes of the reader; tee them
	// into a buffer, so they can be put back in front of the stream.
	header := bytes.NewBuffer(nil)

	detected, err := mimetype.DetectReader(io.TeeReader(reader, header))

	if err != nil {
		return "", nil, err
	}

	return detected.String(), io.MultiReader(header, reader), nil
}

// Match implements [interfaces.ContentTypeDetector].
func (detector *MimetypeContentTypeDetector) Match(
	detected, declared string,
) bool {
	detected, _, _ = mime.ParseMediaType(detected)
	declared, _, _ = mime.ParseMediaType(declared)

	if detected == declared {
		return true
	}

	if m := mimetype.Lookup(detected); m != nil && m.Is(declared) {
		return true
	}

	return slices.Contains(audioContainerAliases[detected], declared)
}

// audioContainerAliases lists the aliases of the detected audio
// containers the mimetype package does not know about. Clients and
// standard libraries declare the very same container under different
// MIME types: e.g. an m4a stream can be declared as both audio/mp4
// and audio/x-m4a, and an ogg stream is detected as application/ogg
// even when it holds an audio track.
var audioContainerAliases = map[string][]string{
	"application/ogg": {"audio/ogg", "video/ogg"},
	"audio/mp4":       {"audio/x-m4a"},
	"audio/x-m4a":     {"audio/mp4"},
	"video/webm":      {"audio/webm"},
}

func NewMimetypeContentTypeDetector() *MimetypeContentTypeDetector {
	return &MimetypeContentTypeDetector{}
}
