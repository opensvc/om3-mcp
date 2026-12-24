package tools

import (
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
)

// LogLevel is the level a log read starts from. Its schema lists the values:
// a model writes warning, or info, otherwise.
type LogLevel string

// inputTypeSchemas are the input types whose schema says more than their Go
// type.
var inputTypeSchemas = map[reflect.Type]*jsonschema.Schema{
	reflect.TypeFor[LogLevel](): {Type: "string", Enum: []any{"error", "warn"}},
}
