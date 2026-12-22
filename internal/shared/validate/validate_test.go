package validate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikimonax/go-smart-meets/internal/shared/validate"
)

type samplePayload struct {
	Name string `validate:"required"`
	Age  int    `validate:"gte=0"`
}

func TestStructAcceptsValidPayload(t *testing.T) {
	t.Parallel()

	require.NoError(t, validate.Struct(samplePayload{Name: "alice", Age: 1}))
}

func TestStructRejectsInvalidPayload(t *testing.T) {
	t.Parallel()

	err := validate.Struct(samplePayload{Name: "", Age: -1})

	assert.Error(t, err)
}
