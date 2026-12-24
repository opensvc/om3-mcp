package core

import (
	"fmt"
	"net/url"
	"time"
)

// logWindowTolerance is how far an entry may be out of the window asked: the
// daemon reads the window in whole seconds and judges a duration on the clock
// of the node, which may differ from the one of the MCP.
const logWindowTolerance = time.Minute

// LogWindow bounds a read of the log of a node or of an instance in time.
// Each bound is a negative duration before now, as -1h, or a RFC 3339 time;
// empty, no bound.
type LogWindow struct {
	Since string `json:"since,omitempty" jsonschema:"the start of the window read, as asked; absent when none was"`
	Until string `json:"until,omitempty" jsonschema:"the end of the window read, as asked; absent when none was"`
}

// logWindowTimes are the bounds of a window, zero for none.
type logWindowTimes struct {
	since, until time.Time
}

// query adds the window to the query of a log, once checked as the daemon
// checks it, and gives its times.
func (w LogWindow) query(query url.Values, now time.Time) (logWindowTimes, error) {
	var times logWindowTimes
	for _, bound := range []struct {
		name, value string
		target      *time.Time
	}{{"since", w.Since, &times.since}, {"until", w.Until, &times.until}} {
		if bound.value == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339Nano, bound.value)
		if err != nil {
			duration, err := time.ParseDuration(bound.value)
			if err != nil || duration > 0 {
				return logWindowTimes{}, fmt.Errorf("%s must be a negative duration before now, such as -90m or -24h, or a RFC 3339 time, such as 2026-12-02T10:00:00Z", bound.name)
			}
			parsed = now.Add(duration)
		}
		*bound.target = parsed
		query.Set(bound.name, bound.value)
	}
	if !times.since.IsZero() && !times.until.IsZero() && times.since.After(times.until) {
		return logWindowTimes{}, fmt.Errorf("since %s is after until %s", w.Since, w.Until)
	}
	return times, nil
}

// check refuses an entry out of the window: a daemon not knowing since and
// until ignores them, and answers its last entries, which are not the ones
// asked.
func (t logWindowTimes) check(node, timestamp string) error {
	at, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil {
		return nil
	}
	if !t.since.IsZero() && at.Before(t.since.Add(-logWindowTolerance)) || !t.until.IsZero() && at.After(t.until.Add(logWindowTolerance)) {
		return fmt.Errorf("the daemon of %s, or the one relaying to it, answered an entry of %s, out of the window: before v3.0.0-rc77 it ignores since and until; read its last lines without them", node, timestamp)
	}
	return nil
}
