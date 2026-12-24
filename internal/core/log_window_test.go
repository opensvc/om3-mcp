package core

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestLogWindowTimes(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 5e8, time.UTC)
	for name, tc := range map[string]struct {
		asked, want LogWindow
		err         string
	}{
		"none":        {},
		"durations":   {asked: LogWindow{Since: "-2h", Until: "-1h"}, want: LogWindow{Since: "2026-12-24T10:00:00Z", Until: "2026-12-24T11:00:00Z"}},
		"zoned":       {asked: LogWindow{Since: "2026-12-24T12:30:00.5+01:00"}, want: LogWindow{Since: "2026-12-24T11:30:00.5Z"}},
		"old, narrow": {asked: LogWindow{Since: "-73h", Until: "-72h"}, want: LogWindow{Since: "2026-12-21T11:00:00Z", Until: "2026-12-21T12:00:00Z"}},
		"the longest": {asked: LogWindow{Since: "-24h"}, want: LogWindow{Since: "2026-12-23T12:00:00Z"}},
		"to come":     {asked: LogWindow{Since: "-1h", Until: "2027-12-24T12:00:00Z"}, want: LogWindow{Since: "2026-12-24T11:00:00Z", Until: "2027-12-24T12:00:00Z"}},
		"too long":    {asked: LogWindow{Since: "-25h"}, err: "must not exceed 24h0m0s"},
		"until alone": {asked: LogWindow{Until: "-1h"}, err: "until requires since"},
		"positive":    {asked: LogWindow{Since: "2h"}, err: "since must be a negative duration"},
		"not a time":  {asked: LogWindow{Since: "-1h", Until: "yesterday"}, err: "until must be a negative duration"},
		"oversized":   {asked: LogWindow{Since: "-" + strings.Repeat("1m", 40)}, err: "since exceeds 64 characters"},
		"reversed":    {asked: LogWindow{Since: "-1h", Until: "-2h"}, err: "is after until"},
	} {
		times, err := tc.asked.times(now, maxLogWindow)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%s: %v, want %q", name, err, tc.err)
			}
			continue
		}
		if window := times.window(); err != nil || window != tc.want {
			t.Errorf("%s: %+v %v", name, window, err)
		}
	}
}

// The log of a whole node is read on a shorter window than the one of an
// instance, or of the entries a filter selects.
func TestTheWindowOfAWholeNodeIsShorter(t *testing.T) {
	for name, tc := range map[string]struct {
		options GetNodeLogsOptions
		refused bool
	}{
		"node":      {GetNodeLogsOptions{}, true},
		"component": {GetNodeLogsOptions{Component: "daemon/imon"}, false},
		"execution": {GetNodeLogsOptions{ExecID: "2fc52a5a-741b-414a-9325-a382bab43282"}, false},
	} {
		tc.options.Node, tc.options.Since = "node-a", "-2h"
		client := &windowLogsClient{}
		_, err := New(client).GetNodeLogs(context.Background(), tc.options)
		if (err != nil) != tc.refused || client.called == tc.refused || tc.refused && !strings.Contains(err.Error(), "must not exceed 1h0m0s") {
			t.Errorf("%s: %v, daemon called: %t", name, err, client.called)
		}
	}
	client := &windowLogsClient{}
	if _, err := New(client).GetInstanceLogs(context.Background(), GetInstanceLogsOptions{Path: "example/svc/cache", Node: "node-a", LogWindow: LogWindow{Since: "-2h"}}); err != nil {
		t.Error(err)
	}
	if at, err := time.Parse(time.RFC3339, client.query.Get("since")); err != nil || time.Since(at) < 2*time.Hour || time.Since(at) > 2*time.Hour+time.Minute {
		t.Errorf("a duration is sent as %q, not as a time: %v", client.query.Get("since"), err)
	}
}

// Both log tools send the window, and refuse the last lines a daemon not
// knowing it answers instead, on the time of the journal rather than the one
// the entry was logged with.
func TestTheLogToolsReadAWindow(t *testing.T) {
	window := LogWindow{Since: "2026-12-24T10:00:00Z", Until: "2026-12-24T11:00:00Z"}
	for name, tc := range map[string]struct {
		journal, logged string
		refused         bool
	}{
		"in":                        {"2026-12-24T10:30:00Z", "2026-12-24T10:30:00Z", false},
		"in, logged before":         {"2026-12-24T10:00:00Z", "2026-12-24T09:59:20Z", false},
		"the second of until":       {"2026-12-24T11:00:00.9Z", "", false},
		"after":                     {"2026-12-24T12:30:00Z", "2026-12-24T12:30:00Z", true},
		"before, no time logged":    {"2020-01-01T00:00:00Z", "", true},
		"after, no journal time":    {"", "2026-12-24T12:30:00Z", true},
		"in, no journal time":       {"", "2026-12-24T10:30:00Z", false},
		"no time at all is refused": {"", "", true},
	} {
		event := `{"MESSAGE":"m","NODE":"node-a","OBJ_PATH":"example/svc/cache"`
		if at, err := time.Parse(time.RFC3339Nano, tc.journal); err == nil {
			event += fmt.Sprintf(`,"__REALTIME_TIMESTAMP":"%d"`, at.UnixMicro())
		}
		if tc.logged != "" {
			event += `,"JSON":"{\"time\":\"` + tc.logged + `\"}"`
		}
		client := &windowLogsClient{event: event + "}"}
		instance, err := New(client).GetInstanceLogs(context.Background(), GetInstanceLogsOptions{Path: "example/svc/cache", Node: "node-a", LogWindow: window})
		if (err != nil) != tc.refused || !tc.refused && instance.LogWindow != window {
			t.Errorf("%s: instance log %+v %v", name, instance, err)
		}
		if !tc.refused {
			if _, err := time.Parse(time.RFC3339Nano, instance.Entries[0].Timestamp); err != nil {
				t.Errorf("%s: timestamp of the instance log: %v", name, err)
			}
		}
		if client.query.Get("since") != window.Since || client.query.Get("until") != window.Until {
			t.Errorf("%s: query %v", name, client.query)
		}
		node, err := New(client).GetNodeLogs(context.Background(), GetNodeLogsOptions{Node: "node-a", LogWindow: window})
		if (err != nil) != tc.refused || !tc.refused && node.LogWindow != window {
			t.Errorf("%s: node log %+v %v", name, node, err)
		}
	}
}

// The reason a daemon refuses a window for is relayed.
func TestTheLogToolsRelayARefusedWindow(t *testing.T) {
	client := &windowLogsClient{err: errors.New("400 Invalid parameter: n1: since")}
	if _, err := New(client).GetNodeLogs(context.Background(), GetNodeLogsOptions{Node: "node-a", LogWindow: LogWindow{Since: "-1h"}}); !errors.Is(err, client.err) {
		t.Error(err)
	}
}

// windowLogsClient keeps the query of a log read, and answers one event.
type windowLogsClient struct {
	JSONGetter
	event  string
	err    error
	called bool
	query  url.Values
}

func (c *windowLogsClient) GetSSE(_ context.Context, _ string, query url.Values, consume func(string, string, []byte) error) error {
	c.called, c.query = true, query
	if c.err != nil || c.event == "" {
		return c.err
	}
	return consume("log", "", []byte(c.event))
}
