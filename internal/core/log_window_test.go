package core

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestLogWindow(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		window  LogWindow
		at, err string
	}{
		"none":                 {at: "2020-01-01T00:00:00Z"},
		"in":                   {window: LogWindow{Since: "-2h", Until: "-1h"}, at: "2026-12-24T10:30:00Z"},
		"in, zoned":            {window: LogWindow{Since: "2026-12-24T11:00:00+01:00"}, at: "2026-12-24T11:00:00.5+01:00"},
		"in, of another clock": {window: LogWindow{Since: "-2h"}, at: "2026-12-24T09:59:30Z"},
		"before":               {window: LogWindow{Since: "-2h"}, at: "2026-12-24T09:00:00Z", err: "v3.0.0-rc77"},
		"after":                {window: LogWindow{Until: "-1h"}, at: "2026-12-24T11:30:00Z", err: "v3.0.0-rc77"},
		"no time":              {window: LogWindow{Since: "-2h"}},
		"positive":             {window: LogWindow{Since: "2h"}, err: "since must be a negative duration"},
		"not a time":           {window: LogWindow{Until: "yesterday"}, err: "until must be a negative duration"},
		"reversed":             {window: LogWindow{Since: "-1h", Until: "-2h"}, err: "is after until"},
	} {
		query := url.Values{}
		times, err := tc.window.query(query, now)
		if err == nil {
			err = times.check("n1", tc.at)
			if query.Get("since") != tc.window.Since || query.Get("until") != tc.window.Until || query.Has("since") != (tc.window.Since != "") {
				t.Errorf("%s: query %v", name, query)
			}
		}
		if tc.err == "" && err != nil || tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
			t.Errorf("%s: %v, want %q", name, err, tc.err)
		}
	}
}

// Both log tools send the window, and refuse the last lines a daemon not
// knowing it answers instead.
func TestTheLogToolsReadAWindow(t *testing.T) {
	window := LogWindow{Since: "2026-12-24T10:00:00Z", Until: "2026-12-24T11:00:00Z"}
	query := url.Values{"follow": {"false"}, "lines": {"51"}, "since": {window.Since}, "until": {window.Until}}
	for at, refused := range map[string]bool{"2026-12-24T10:30:00Z": false, "2026-12-24T12:30:00Z": true} {
		event := [][]byte{instanceLogEvent(t, at, "m", "daemon/imon", "")}
		instance, err := New(&instanceLogsClient{t: t, path: "/api/node/name/node-a/instance/path/example/svc/cache/log", query: query, events: event}).
			GetInstanceLogs(context.Background(), GetInstanceLogsOptions{Path: "example/svc/cache", Node: "node-a", LogWindow: window})
		if (err != nil) != refused || !refused && instance.LogWindow != window {
			t.Errorf("instance log at %s: %+v %v", at, instance, err)
		}
		node, err := New(&instanceLogsClient{t: t, path: "/api/node/name/node-a/log", query: query, events: event}).
			GetNodeLogs(context.Background(), GetNodeLogsOptions{Node: "node-a", LogWindow: window})
		if (err != nil) != refused || !refused && node.LogWindow != window {
			t.Errorf("node log at %s: %+v %v", at, node, err)
		}
	}
}
