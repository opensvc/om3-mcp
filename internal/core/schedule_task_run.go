package core

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
)

// ScheduleTaskRun is how the last run of a scheduled task ended on the node
// of the entry. The schedule of the daemon tells when a task last ran, not
// how: on 2026-12-24 an agent answered that no task of dev5 failed, from
// list_schedules, while one failed every 10 minutes. The session a task publishes for
// its last run is left out: the daemon logs the error of a scheduled run under
// its own session, and none was found under the one of the run.
type ScheduleTaskRun struct {
	LastRunExitCode *int   `json:"last_run_exitcode,omitempty" jsonschema:"for a task, the exit code of its last run ended on this node: 0 succeeded, another failed unless the retcodes keyword of the task says otherwise, its error being in get_instance_logs of this node, min_level error; absent when the node knows of no run ended, as after a stop, and for the other actions"`
	LastRunEndedAt  string `json:"last_run_ended_at,omitempty" jsonschema:"when the run last_run_exitcode is of ended: earlier than last_run_at while a later run is still going"`
}

// scheduledTask gives the resource id of the task an entry runs, empty for
// an entry running none.
func scheduledTask(entry ScheduleEntry) string {
	rid, ok := strings.CutSuffix(entry.Key, ".schedule")
	if !ok || entry.Action != "run" || !strings.HasPrefix(rid, "task#") {
		return ""
	}
	return rid
}

// addTaskRuns completes the entries of tasks with how their last run ended,
// from the status of the instances, and tells whether that was left unread:
// the schedules are worth answering without it, provided no failure is taken
// for none.
func (s *Service) addTaskRuns(ctx context.Context, target scheduleTarget, entries []ScheduleEntry) (unread bool) {
	tasks := false
	for _, entry := range entries {
		tasks = tasks || scheduledTask(entry) != ""
	}
	if !target.hasObject || !tasks {
		return false
	}
	query := url.Values{"path": {target.object.Path}}
	if target.node != "" {
		query.Set("node", target.node)
	}
	var response daemonInstanceList
	if err := s.client.GetJSON(ctx, "/api/instance", query, &response); err != nil {
		return true
	}
	runs := make(map[[2]string]ScheduleTaskRun)
	read := make(map[[2]string]bool)
	for _, item := range response.Items {
		if item.Meta.Object != target.object.Path || item.Data.Status == nil {
			continue
		}
		for rid, resource := range item.Data.Status.Resources {
			if strings.HasPrefix(rid, "task#") {
				task := [2]string{item.Meta.Node, rid}
				runs[task], read[task] = projectTaskRun(resource.Info)
			}
		}
	}
	for index, entry := range entries {
		if rid := scheduledTask(entry); rid != "" {
			task := [2]string{entry.Node, rid}
			entries[index].ScheduleTaskRun = runs[task]
			unread = unread || !read[task]
		}
	}
	return unread
}

// projectTaskRun reads the last run a task publishes in its status, empty for
// a task that publishes none, and tells whether it could read it.
func projectTaskRun(info json.RawMessage) (ScheduleTaskRun, bool) {
	var raw struct {
		ExitCode *int   `json:"last_run_exitcode"`
		EndedAt  string `json:"last_run_at"`
	}
	if len(info) == 0 {
		return ScheduleTaskRun{}, true
	}
	if err := json.Unmarshal(info, &raw); err != nil {
		return ScheduleTaskRun{}, false
	}
	if raw.ExitCode == nil {
		return ScheduleTaskRun{}, true
	}
	run := ScheduleTaskRun{LastRunExitCode: raw.ExitCode}
	if validateScheduleTimestamp("last_run_at", &raw.EndedAt) == nil {
		run.LastRunEndedAt = setTimeOrEmpty(raw.EndedAt)
	}
	return run, true
}
