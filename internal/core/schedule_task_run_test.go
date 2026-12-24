package core

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

const taskSchedules = `{"kind":"ScheduleList","items":[
	{"kind":"ScheduleItem","meta":{"node":"n1","object":"prod/svc/a"},"data":{"action":"run","key":"task#backup.schedule","last_run_at":"2026-12-24T16:17:49Z","schedule":"@10m"}},
	{"kind":"ScheduleItem","meta":{"node":"n2","object":"prod/svc/a"},"data":{"action":"run","key":"task#backup.schedule","schedule":"@10m"}},
	{"kind":"ScheduleItem","meta":{"node":"n1","object":"prod/svc/a"},"data":{"action":"status","key":"status_schedule","schedule":"@10m"}}
]}`

// A scheduled task tells how its last run ended on each node, and an outcome
// the MCP could not read is told unread, never taken for no failure.
func TestListSchedulesTellsHowTheLastRunOfATaskEnded(t *testing.T) {
	const session = "de103baf-ef15-4d72-ae5b-e6c1ec870fc9"
	instance := func(node, status string) string {
		return `{"meta":{"node":"` + node + `","object":"prod/svc/a"},"data":{"status":` + status + `}}`
	}
	failed := `{"resources":{"task#backup":{"info":{"last_run_at":"2026-12-24T16:17:50Z","last_run_exitcode":4,"last_run_session_id":"` + session + `"}},"fs#1":{"info":["any"]}}}`
	for name, test := range map[string]struct {
		instances  string
		n1, n2     string
		wantUnread bool
	}{
		"failed on n1, succeeded on n2": {
			instances: instance("n1", failed) + "," + instance("n2", `{"resource":{"task#backup":{"info":{"last_run_exitcode":0,"last_run_at":"0001-01-01T00:00:00Z","last_run_session_id":"00000000-0000-0000-0000-000000000000"}}}}`),
			n1:        `{"last_run_exitcode":4,"last_run_ended_at":"2026-12-24T16:17:50Z"}`,
			n2:        `{"last_run_exitcode":0}`,
		},
		"never run on n2":           {instances: instance("n1", failed) + "," + instance("n2", `{"resources":{"task#backup":{}}}`), n1: `{"last_run_exitcode":4,"last_run_ended_at":"2026-12-24T16:17:50Z"}`, n2: `{}`},
		"no status of n2":           {instances: instance("n1", `{"resources":{}}`) + "," + instance("n2", "null"), n1: `{}`, n2: `{}`, wantUnread: true},
		"instances not readable":    {n1: `{}`, n2: `{}`, wantUnread: true},
		"an outcome of an odd type": {instances: instance("n1", `{"resources":{"task#backup":{"info":{"last_run_exitcode":"4"}}}}`) + "," + instance("n2", `{"resources":{"task#backup":{}}}`), n1: `{}`, n2: `{}`, wantUnread: true},
		"a task the status lacks":   {instances: instance("n1", `{"resources":{"task#backup":{}}}`) + "," + instance("n2", `{"resources":{"task#other":{"info":{"last_run_exitcode":1}}}}`), n1: `{}`, n2: `{}`, wantUnread: true},
		"another object": {
			instances: instance("n1", `{"resources":{"task#backup":{}}}`) + "," + instance("n2", `{"resources":{"task#backup":{}}}`) + "," + strings.ReplaceAll(instance("n1", failed), "prod/svc/a", "prod/svc/b"),
			n1:        `{}`, n2: `{}`,
		},
		"a time not valid": {
			instances: instance("n1", `{"resources":{"task#backup":{"info":{"last_run_exitcode":1,"last_run_at":"yesterday"}}}}`) + "," + instance("n2", failed),
			n1:        `{"last_run_exitcode":1}`,
			n2:        `{"last_run_exitcode":4,"last_run_ended_at":"2026-12-24T16:17:50Z"}`,
		},
	} {
		client := &payloadsGetter{payloads: map[string]string{"/api/object/path/prod/svc/a/schedule": taskSchedules}}
		if test.instances != "" {
			client.payloads["/api/instance"] = `{"items":[` + test.instances + `]}`
		}
		result, err := New(client).ListSchedules(t.Context(), ListSchedulesOptions{Scope: ScheduleScopeObject, Path: "prod/svc/a"})
		if err != nil || result.Count != 3 {
			t.Fatalf("%s: got %+v, %v", name, result, err)
		}
		if query := client.queries["/api/instance"]; !reflect.DeepEqual(query, url.Values{"path": {"prod/svc/a"}}) {
			t.Errorf("%s: instances read with %v", name, query)
		}
		for _, entry := range result.Schedules {
			want := map[string]string{"n1task#backup.schedule": test.n1, "n2task#backup.schedule": test.n2, "n1status_schedule": `{}`}[entry.Node+entry.Key]
			if got, _ := json.Marshal(entry.ScheduleTaskRun); string(got) != want {
				t.Errorf("%s: %s of %s: got %s, want %s", name, entry.Key, entry.Node, got, want)
			}
		}
		if result.TaskRunsUnread != test.wantUnread {
			t.Errorf("%s: unread %t", name, result.TaskRunsUnread)
		}
	}
}

// Only an entry running a task costs the read of the instances, of its node
// when the scope is one instance.
func TestListSchedulesReadsTheInstancesForTasksOnly(t *testing.T) {
	route := "/api/node/name/n1/instance/path/prod/svc/a/schedule"
	items := strings.Split(taskSchedules, "\n")
	for name, test := range map[string]struct {
		line string
		want url.Values
	}{
		"a task":                   {strings.TrimSuffix(items[1], ","), url.Values{"path": {"prod/svc/a"}, "node": {"n1"}}},
		"no task":                  {items[3], nil},
		"another action of a task": {strings.Replace(strings.TrimSuffix(items[1], ","), `"action":"run"`, `"action":"info"`, 1), nil},
		"a run of no task":         {strings.Replace(strings.TrimSuffix(items[1], ","), "task#backup", "sync#backup", 1), nil},
	} {
		client := &payloadsGetter{payloads: map[string]string{route: `{"kind":"ScheduleList","items":[` + test.line + `]}`}}
		if _, err := New(client).ListSchedules(t.Context(), ListSchedulesOptions{Scope: ScheduleScopeInstance, Path: "prod/svc/a", Node: "n1"}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := client.queries["/api/instance"]; !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: instances read with %v, want %v", name, got, test.want)
		}
	}
}
