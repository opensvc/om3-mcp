package core

import (
	"fmt"
	"net/url"
	"strconv"
)

// logLevelPriorities are the levels a log read may start from, with the
// journald priority om3 logs each under. The levels below are not offered:
// info holds nearly every entry, and the daemon took 14 seconds to read a day
// of them on dev5 on 2026-12-24, 0.2 second from warn.
var logLevelPriorities = map[string]int{"error": 3, "warn": 4}

// addMinLevel keeps, in a log read, the entries of level and of the more
// severe ones, and gives the highest priority they have; an empty level keeps
// every entry. The daemon reads each filter as a journal match: matches on
// the same field are alternatives.
func addMinLevel(query url.Values, level string) (int, error) {
	if level == "" {
		return 0, nil
	}
	most, ok := logLevelPriorities[level]
	if !ok {
		return 0, fmt.Errorf("min_level must be error or warn")
	}
	for priority := range most + 1 {
		query.Add("filter", "PRIORITY="+strconv.Itoa(priority))
	}
	return most, nil
}

// checkLogPriority refuses an entry less severe than the level asked for:
// taken for one of them, it would tell an error that is not. An entry whose
// priority the journal does not give is kept.
func checkLogPriority(level string, most int, priority string) error {
	if level == "" || priority == "" {
		return nil
	}
	if value, err := strconv.Atoi(priority); err != nil || value > most {
		return fmt.Errorf("log returned an entry of priority %q, below the level %s", boundInstanceLogField(priority), level)
	}
	return nil
}
