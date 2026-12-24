package tools

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/opensvc/om3-mcp/internal/core"
)

// journalClient keeps the query of the last log read, and gives no entry.
type journalClient struct{ query url.Values }

func (c *journalClient) GetJSON(context.Context, string, url.Values, any) error {
	return errors.New("unexpected JSON request")
}

func (c *journalClient) GetSSE(_ context.Context, _ string, query url.Values, _ func(string, string, []byte) error) error {
	c.query = query
	return nil
}

// The filters a model gives reach the daemon, and a level that is none is
// refused with the ones there are, before any call.
func TestTheLogToolsPassTheirFilters(t *testing.T) {
	client := &journalClient{}
	server := mcp.NewServer(&mcp.Implementation{Name: "om3-mcp", Version: "test"}, nil)
	registrar, err := NewRegistrar(server)
	if err != nil {
		t.Fatal(err)
	}
	service := core.New(client)
	if err := errors.Join(RegisterNodeTools(registrar, service), RegisterInstanceTools(registrar, service)); err != nil {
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

	for _, test := range []struct{ tool, arguments, filters, paths, refused string }{
		{tool: "get_node_logs", arguments: `{"node":"n1","min_level":"warn","path":"prod/svc/a"}`, filters: "PRIORITY=0 PRIORITY=1 PRIORITY=2 PRIORITY=3 PRIORITY=4", paths: "prod/svc/a"},
		{tool: "get_instance_logs", arguments: `{"node":"n1","path":"prod/svc/a","min_level":"error"}`, filters: "PRIORITY=0 PRIORITY=1 PRIORITY=2 PRIORITY=3"},
		{tool: "get_node_logs", arguments: `{"node":"n1"}`},
		{tool: "get_node_logs", arguments: `{"node":"n1","min_level":"warning"}`, refused: "[error warn]"},
		{tool: "get_instance_logs", arguments: `{"node":"n1","path":"prod/svc/a","min_level":"info"}`, refused: "[error warn]"},
	} {
		client.query = nil
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: test.tool, Arguments: json.RawMessage(test.arguments)})
		if err != nil {
			t.Fatal(err)
		}
		if test.refused != "" {
			if !result.IsError || !strings.Contains(resultText(result), test.refused) || client.query != nil {
				t.Errorf("%s %s: got %s, query %v", test.tool, test.arguments, resultText(result), client.query)
			}
			continue
		}
		if result.IsError {
			t.Fatalf("%s %s: %s", test.tool, test.arguments, resultText(result))
		}
		if filters, paths := strings.Join(client.query["filter"], " "), client.query.Get("paths"); filters != test.filters || paths != test.paths {
			t.Errorf("%s %s: filters %q, paths %q", test.tool, test.arguments, filters, paths)
		}
	}
}
