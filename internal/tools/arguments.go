package tools

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// OmitNullArguments is a receiving middleware that reads an argument of a
// tool call sent as null as an argument not sent. A model fills the
// optional properties it does not use with null, as {"cursor": null}; the
// SDK would refuse the whole call for it, the schema of an optional string
// admitting no null. Only the properties at the top of the arguments are
// read so: a null inside a value is left to the schema of the tool, and a
// required property sent as null is refused as missing.
func OmitNullArguments(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		if call, ok := request.(*mcp.CallToolRequest); ok && method == "tools/call" && call.Params != nil {
			call.Params.Arguments = withoutNulls(call.Params.Arguments)
		}
		return next(ctx, method, request)
	}
}

// withoutNulls is arguments without its top-level properties that are null,
// or arguments unchanged when it is not a JSON object or holds none.
func withoutNulls(arguments json.RawMessage) json.RawMessage {
	var properties map[string]json.RawMessage
	if json.Unmarshal(arguments, &properties) != nil || properties == nil {
		return arguments
	}
	removed := false
	for name, value := range properties {
		if string(value) == "null" {
			delete(properties, name)
			removed = true
		}
	}
	if !removed {
		return arguments
	}
	encoded, err := json.Marshal(properties)
	if err != nil {
		return arguments
	}
	return encoded
}
