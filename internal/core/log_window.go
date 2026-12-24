package core

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

const (
	// maxLogWindow is the longest window read of the log of an instance, or
	// of the entries of a node a filter selects, and maxNodeLogWindow the one
	// of a whole node: the daemon reads every entry of a window to give its
	// last lines, 320 MB in more than 15 seconds for a day of a node of dev5
	// on 2026-12-24.
	maxLogWindow     = 24 * time.Hour
	maxNodeLogWindow = time.Hour

	maxLogWindowBoundLength = 64

	// logWindowTolerance is how far an entry may be out of the window asked:
	// the daemon reads the journal in whole seconds.
	logWindowTolerance = 2 * time.Second
)

// LogWindow bounds a read of the log of a node or of an instance in time.
// Each bound asked is a negative duration before now, as -1h, or a RFC 3339
// time; empty, no bound. The bounds given back are the times read.
type LogWindow struct {
	Since string `json:"since,omitempty" jsonschema:"the start of the window read, in UTC, a duration being counted from the clock of the MCP; absent when no window was asked"`
	Until string `json:"until,omitempty" jsonschema:"the end of the window read, in UTC; absent when none was asked, the window ending now"`
}

// logWindowTimes are the bounds of a window, zero for none.
type logWindowTimes struct {
	since, until time.Time
}

// times gives the bounds of a window of at most longest, refused as the daemon
// refuses them.
func (w LogWindow) times(now time.Time, longest time.Duration) (logWindowTimes, error) {
	var times logWindowTimes
	now = now.UTC().Truncate(time.Second)
	for _, bound := range []struct {
		name, value string
		target      *time.Time
	}{{"since", w.Since, &times.since}, {"until", w.Until, &times.until}} {
		if bound.value == "" {
			continue
		}
		if len(bound.value) > maxLogWindowBoundLength {
			return logWindowTimes{}, fmt.Errorf("%s exceeds %d characters", bound.name, maxLogWindowBoundLength)
		}
		at, err := time.Parse(time.RFC3339Nano, bound.value)
		if err != nil {
			duration, err := time.ParseDuration(bound.value)
			if err != nil || duration > 0 {
				return logWindowTimes{}, fmt.Errorf("%s must be a negative duration before now, such as -30m, or a RFC 3339 time, such as 2026-12-02T10:00:00Z", bound.name)
			}
			at = now.Add(duration)
		}
		*bound.target = at.UTC()
	}
	if times.until.IsZero() && times.since.IsZero() {
		return times, nil
	}
	if times.since.IsZero() {
		return logWindowTimes{}, fmt.Errorf("until requires since: the daemon would read the log from its start")
	}
	if !times.until.IsZero() && times.since.After(times.until) {
		return logWindowTimes{}, fmt.Errorf("since %s is after until %s", w.Since, w.Until)
	}
	end := now
	if !times.until.IsZero() && times.until.Before(now) {
		end = times.until
	}
	if end.Sub(times.since) > longest {
		return logWindowTimes{}, fmt.Errorf("the window from since to until, now by default, must not exceed %s for this read: move both to read further back", longest)
	}
	return times, nil
}

// window gives the bounds as sent to the daemon: absolute, for the clock of
// the node not to move them.
func (t logWindowTimes) window() LogWindow {
	var window LogWindow
	if !t.since.IsZero() {
		window.Since = t.since.Format(time.RFC3339Nano)
	}
	if !t.until.IsZero() {
		window.Until = t.until.Format(time.RFC3339Nano)
	}
	return window
}

func (w LogWindow) addTo(query url.Values) {
	if w.Since != "" {
		query.Set("since", w.Since)
	}
	if w.Until != "" {
		query.Set("until", w.Until)
	}
}

// check refuses an entry out of the window: a daemon not knowing since and
// until ignores them, and answers its last entries, which are not the ones
// asked. The entry is judged on the time the journal gives it, the one the
// window is read on, else on the one it was logged with.
func (t logWindowTimes) check(node string, data []byte, logged string) error {
	if t.since.IsZero() {
		return nil
	}
	var journal struct {
		Timestamp string `json:"__REALTIME_TIMESTAMP"`
	}
	if json.Unmarshal(data, &journal) == nil && journal.Timestamp != "" {
		logged = journalTime(journal.Timestamp)
	}
	at, err := time.Parse(time.RFC3339Nano, logged)
	if err != nil {
		return fmt.Errorf("the daemon of %s answered an entry without a time, which cannot be told to be in the window", node)
	}
	if at.Before(t.since.Add(-logWindowTolerance)) || !t.until.IsZero() && at.After(t.until.Add(logWindowTolerance)) {
		return fmt.Errorf("the daemon of %s, or the one relaying to it, answered an entry of %s, out of the window: before v3.0.0-rc77 it ignores since and until; read its last lines without them", node, at.UTC().Format(time.RFC3339))
	}
	return nil
}

// journalTime gives as RFC 3339 the time of a journal entry, in microseconds,
// and anything else as it is.
func journalTime(timestamp string) string {
	micros, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return timestamp
	}
	return time.UnixMicro(micros).UTC().Format(time.RFC3339Nano)
}
