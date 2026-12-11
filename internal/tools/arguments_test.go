package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type pagedInput struct {
	Node   string `json:"node" jsonschema:"the node"`
	Cursor string `json:"cursor,omitempty" jsonschema:"the cursor of the next page"`
}

// callPaged registers one tool with a required node and an optional cursor,
// behind OmitNullArguments, and calls it with arguments as a client sends
// them; it returns the result and the input the tool received.
func callPaged(t *testing.T, arguments string) (*mcp.CallToolResult, pagedInput) {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "om3-mcp", Version: "test"}, nil)
	server.AddReceivingMiddleware(OmitNullArguments)
	registrar, err := NewRegistrar(server)
	if err != nil {
		t.Fatal(err)
	}
	var received pagedInput
	tool := &mcp.Tool{Name: "list_cluster_objects", Title: "List cluster objects", Description: "List the objects.", Annotations: readOnlyClosedWorldAnnotations()}
	if err := registerTool(registrar, tool, func(_ context.Context, _ *mcp.CallToolRequest, in pagedInput) (*mcp.CallToolResult, emptyOutput, error) {
		received = in
		return nil, emptyOutput{}, nil
	}, false); err != nil {
		t.Fatal(err)
	}
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "v0"}, nil).Connect(t.Context(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_cluster_objects", Arguments: json.RawMessage(arguments)})
	if err != nil {
		t.Fatal(err)
	}
	return result, received
}

func TestAnOptionalArgumentSentAsNullIsNotSent(t *testing.T) {
	result, received := callPaged(t, `{"node": "n1", "cursor": null}`)
	if result.IsError {
		t.Fatalf("refused: %s", resultText(result))
	}
	if received != (pagedInput{Node: "n1"}) {
		t.Fatalf("received %+v, want the node alone", received)
	}
}

func TestARequiredArgumentSentAsNullIsMissing(t *testing.T) {
	result, _ := callPaged(t, `{"node": null}`)
	if text := resultText(result); !result.IsError || !strings.Contains(text, "node") {
		t.Fatalf("got %q (error %v), want the node refused as missing", text, result.IsError)
	}
}

func TestArgumentsWithoutNullAreUnchanged(t *testing.T) {
	for _, arguments := range []string{`{"node": "n1", "cursor": "c2"}`, `{"node": {"name": null}}`, `[null]`, `null`, ``} {
		if got := string(withoutNulls(json.RawMessage(arguments))); got != arguments {
			t.Errorf("withoutNulls(%s) = %s, want it unchanged", arguments, got)
		}
	}
	if got := string(withoutNulls(json.RawMessage(`{"node": "n1", "cursor": null, "tag": null}`))); got != `{"node":"n1"}` {
		t.Errorf("got %s, want the node alone", got)
	}
}
