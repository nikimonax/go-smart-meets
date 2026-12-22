package metainfo_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nikimonax/go-smart-meets/internal/shared/metainfo"
)

func TestVersion(t *testing.T) {
	t.Parallel()

	version := metainfo.Version()

	assert.Contains(t, version, metainfo.AppName)
	assert.Contains(t, version, metainfo.BuildVersion)
	assert.Contains(t, version, metainfo.BuildDate)
	assert.Contains(t, version, metainfo.BuildCommit)

	// the components are rendered in a stable order
	assert.Less(
		t,
		strings.Index(version, metainfo.AppName),
		strings.Index(version, metainfo.BuildCommit),
	)
}
