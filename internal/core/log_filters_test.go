package core

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

var errorPriorities = []string{"PRIORITY=0", "PRIORITY=1", "PRIORITY=2", "PRIORITY=3"}

// logEventOf is an entry of an object, at a level the journal keeps as
// priority.
func logEventOf(t *testing.T, object, level, priority string) []byte {
	t.Helper()
	nested, err := json.Marshal(daemonInstanceLogPayload{Timestamp: "2026-12-24T12:00:00Z", Level: level, Message: "exit code 1", Node: "node-a", Object: object})
	if err != nil {
		t.Fatal(err)
	}
	event, err := json.Marshal(map[string]string{"JSON": string(nested), "PRIORITY": priority})
	if err != nil {
		t.Fatal(err)
	}
	return event
}

// A level and a path are filters of the journal: the window of a read they
// narrow is the longest, and an entry they should have left out is refused.
func TestGetNodeLogsFiltersByLevelAndPath(t *testing.T) {
	day := LogWindow{Since: "2026-12-24T00:00:00Z", Until: "2026-12-24T23:00:00Z"}
	for name, test := range map[string]struct {
		options GetNodeLogsOptions
		query   url.Values
		event   []byte
		wantErr string
	}{
		"errors": {
			options: GetNodeLogsOptions{MinLevel: "error", LogWindow: day},
			query:   url.Values{"filter": errorPriorities}, event: logEventOf(t, "", "error", "3"),
		},
		"warnings and a component": {
			options: GetNodeLogsOptions{MinLevel: "warn", Component: "daemon/imon"},
			query:   url.Values{"filter": append(append([]string{"PKG=daemon/imon"}, errorPriorities...), "PRIORITY=4")},
		},
		"a path": {
			options: GetNodeLogsOptions{Path: "root/svc/foo", LogWindow: day},
			query:   url.Values{"paths": {"foo"}}, event: logEventOf(t, "foo", "info", "6"),
		},
		"an info given for an error": {
			options: GetNodeLogsOptions{MinLevel: "error"}, query: url.Values{"filter": errorPriorities},
			event: logEventOf(t, "", "info", "6"), wantErr: "below the level error",
		},
		"a priority that is none": {
			options: GetNodeLogsOptions{MinLevel: "error"}, query: url.Values{"filter": errorPriorities},
			event: logEventOf(t, "", "error", "high"), wantErr: "below the level error",
		},
		"no priority": {
			options: GetNodeLogsOptions{MinLevel: "error"}, query: url.Values{"filter": errorPriorities},
			event: logEventOf(t, "", "error", ""),
		},
		"no object": {
			options: GetNodeLogsOptions{Path: "prod/svc/a"}, query: url.Values{"paths": {"prod/svc/a"}},
			event: logEventOf(t, "", "info", "6"), wantErr: "unexpected object",
		},
		"another object": {
			options: GetNodeLogsOptions{Path: "prod/svc/a"}, query: url.Values{"paths": {"prod/svc/a"}},
			event: logEventOf(t, "prod/svc/b", "info", "6"), wantErr: "unexpected object",
		},
		"a level not offered": {options: GetNodeLogsOptions{MinLevel: "info"}, wantErr: "min_level must be error or warn"},
		"a selector":          {options: GetNodeLogsOptions{Path: "prod/svc/*"}, wantErr: "characters of a selector"},
		"a day of a whole node": {
			options: GetNodeLogsOptions{LogWindow: day}, wantErr: "1h",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if test.query != nil {
				test.query.Set("follow", "false")
				test.query.Set("lines", "51")
				if test.options.Since != "" {
					test.query.Set("since", test.options.Since)
					test.query.Set("until", test.options.Until)
				}
			}
			client := &instanceLogsClient{t: t, path: "/api/node/name/node-a/log", query: test.query}
			if test.event != nil {
				client.events = [][]byte{test.event}
			}
			test.options.Node = "node-a"
			result, err := New(client).GetNodeLogs(t.Context(), test.options)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("got error %v, want %q", err, test.wantErr)
				}
				return
			}
			if err != nil || result.Count != len(client.events) || result.MinLevel != test.options.MinLevel {
				t.Fatalf("got %+v, %v", result, err)
			}
			if test.options.Path != "" && result.Path != "foo" {
				t.Errorf("got path %q", result.Path)
			}
		})
	}
}

func TestGetInstanceLogsFiltersByLevel(t *testing.T) {
	client := &instanceLogsClient{
		t: t, path: "/api/node/name/node-a/instance/path/prod/svc/a/log",
		query:  url.Values{"follow": {"false"}, "lines": {"51"}, "filter": errorPriorities},
		events: [][]byte{logEventOf(t, "prod/svc/a", "error", "3")},
	}
	options := GetInstanceLogsOptions{Path: "prod/svc/a", Node: "node-a", MinLevel: "error"}
	result, err := New(client).GetInstanceLogs(t.Context(), options)
	if err != nil || result.Count != 1 || result.MinLevel != "error" || result.Entries[0].Level != "error" {
		t.Fatalf("got %+v, %v", result, err)
	}
	client.events = [][]byte{logEventOf(t, "prod/svc/a", "info", "6")}
	if _, err := New(client).GetInstanceLogs(t.Context(), options); err == nil || !strings.Contains(err.Error(), "below the level error") {
		t.Errorf("an info was given for an error: %v", err)
	}
	options.MinLevel = "debug"
	if _, err := New(client).GetInstanceLogs(t.Context(), options); err == nil || client.calls != 2 {
		t.Errorf("a level not offered: error %v after %d calls", err, client.calls)
	}
}
