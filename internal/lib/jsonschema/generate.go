package jsonschema

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"reflect"

	"github.com/invopop/jsonschema"
)

func Generate[T any]() (map[string]any, error) {
	reflector := jsonschema.Reflector{
		AllowAdditionalProperties: false,
		DoNotReference:            true,
	}

	schema := reflector.ReflectFromType(reflect.TypeFor[T]())

	data, err := json.Marshal(schema)

	if err != nil {
		return nil, err
	}

	var raw map[string]jsontext.Value

	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}

	// Meta keywords unsupported by the Structured Outputs subset.
	delete(raw, "$schema")
	delete(raw, "$id")

	result := make(map[string]any, len(raw))

	for key, value := range raw {
		result[key] = value
	}

	return result, nil
}
