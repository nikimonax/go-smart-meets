package jsonschema_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikimonax/go-smart-meets/internal/lib/jsonschema"
)

type sampleDecision struct {
	Decision string `json:"decision" jsonschema_description:"the decision"`
}

type sampleStruct struct {
	Name      string           `json:"name"      jsonschema_description:"a name"`
	Count     int              `json:"count"`
	Decisions []sampleDecision `json:"decisions"`
}

func TestGenerate(t *testing.T) {
	t.Parallel()

	schema, err := jsonschema.Generate[sampleStruct]()

	require.NoError(t, err)

	// the Structured Outputs subset keywords are dropped
	assert.NotContains(t, schema, "$schema")
	assert.NotContains(t, schema, "$id")

	raw, err := json.Marshal(schema)
	require.NoError(t, err)

	var decoded struct {
		Type                 string `json:"type"`
		AdditionalProperties bool   `json:"additionalProperties"`
		Properties           map[string]struct {
			Description string `json:"description"`
		} `json:"properties"`
	}
	require.NoError(t, json.Unmarshal(raw, &decoded))

	assert.Equal(t, "object", decoded.Type)
	assert.False(t, decoded.AdditionalProperties)

	require.Contains(t, decoded.Properties, "name")
	assert.Equal(t, "a name", decoded.Properties["name"].Description)
	assert.Contains(t, decoded.Properties, "count")
	assert.Contains(t, decoded.Properties, "decisions")
}
