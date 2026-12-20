package object

import (
	"bytes"
	"io"
	"testing"
)

func TestMimetypeContentTypeDetectorDetect(t *testing.T) {
	t.Parallel()

	detector := NewMimetypeContentTypeDetector()

	content := append([]byte("RIFF\x24\x00\x00\x00WAVE"), make([]byte, 64)...)

	detected, reader, err := detector.Detect(bytes.NewReader(content))

	if err != nil {
		t.Fatalf("detect: %v", err)
	}

	if detected != "audio/wav" {
		t.Fatalf("detected %q, want %q", detected, "audio/wav")
	}

	// the bytes consumed during the detection must be put back, so the
	// whole content stays readable.
	rest, err := io.ReadAll(reader)

	if err != nil {
		t.Fatalf("read content: %v", err)
	}

	if !bytes.Equal(rest, content) {
		t.Fatalf("content altered: got %d bytes, want %d", len(rest), len(content))
	}
}

func TestMimetypeContentTypeDetectorMatch(t *testing.T) {
	t.Parallel()

	detector := NewMimetypeContentTypeDetector()

	tests := []struct {
		detected string
		declared string
		want     bool
	}{
		{"audio/wav", "audio/wav", true},
		{"audio/wav", "audio/x-wav", true},                // known alias
		{"audio/mpeg", "audio/mp3", true},                 // known alias
		{"audio/mpeg", "audio/wav", false},                // different formats
		{"audio/x-m4a", "audio/mp4", true},                // container alias
		{"audio/mp4", "audio/x-m4a", true},                // container alias
		{"application/ogg", "audio/ogg", true},            // container alias
		{"video/webm", "audio/webm", true},                // container alias
		{"text/plain; charset=utf-8", "text/plain", true}, // parameters ignored
		{"", "text/plain", false},
	}

	for _, test := range tests {
		if got := detector.Match(test.detected, test.declared); got != test.want {
			t.Errorf(
				"Match(%q, %q) = %v, want %v",
				test.detected, test.declared, got, test.want,
			)
		}
	}
}
