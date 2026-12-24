package core

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

// The blocks below are what om3 v3.0.3 writes, encoded by its own types.
const (
	om303Schedule = `{"action":"run","schedule":"","key":"task#1.schedule","max_parallel":0,"require_collector":false,"require_provisioned":false,"on":["NetworkPeersUpdated,name=backend1"],"pace":"@30s","one_instance":true`
	om303Config   = `{"csum":"c1","priority":0,"scope":["n1"],"updated_at":"2026-12-24T10:00:00Z","schedules":[` + om303Schedule + `}],"drpnodes":["n9","n8"],"orchestrate":"","placement_policy":"","resource":null,"stonith":false,"subset":null,"is_disabled":false}`
	om303Monitor  = `{"global_expect":"init","global_expect_updated_at":"0001-01-01T00:00:00Z","global_expect_options":null,"is_leader":false,"is_ha_leader":false,"local_expect":"init","local_expect_updated_at":"0001-01-01T00:00:00Z","orchestration_id":"00000000-0000-0000-0000-000000000000","orchestration_is_done":false,"session_id":"00000000-0000-0000-0000-000000000000","state":"idle","state_updated_at":"2026-12-24T10:00:00Z","issues":["purged at T, this version of the config deleted"],"monitor_action_executed_at":"0001-01-01T00:00:00Z","preserved":false,"updated_at":"2026-12-24T10:00:00Z"}`
	om303Resource = `{"label":"l","status":"warn","type":"sync.rsync","provisioned":{"mtime":"0001-01-01T00:00:00Z","state":"undef"},"stopped":true,"rpo_breached_at":"2026-12-24T10:00:00Z"}`
	om303Status   = `{"avail":"up","frozen_at":"0001-01-01T00:00:00Z","last_started_at":"0001-01-01T00:00:00Z","overall":"undef","provisioned":"undef","resource":{"sync#1":` + om303Resource + `},"status_group":{"ip":"up","sync":"warn"},"stopped_at":"2026-12-24T10:00:00Z","updated_at":"2026-12-24T10:00:00Z","config_csum":"c0","usage":{"used":512,"size":1024,"measured_at":"2026-12-24T10:00:00Z"},"rpo_breached_at":"2026-12-24T10:00:00Z"}`
	om303At       = "2026-12-24T10:00:00Z"
)

func TestGetInstanceStatusGivesTheFieldsOfOm303(t *testing.T) {
	endpoint := "/api/node/name/n1/instance/path/prod/svc/app"
	read := func(config, monitor, status string) InstanceStatusSnapshot {
		t.Helper()
		client := &recordingJSONGetter{t: t, path: endpoint, query: url.Values{}, payload: `{"kind":"InstanceItem","meta":{"node":"n1","object":"prod/svc/app"},"data":{"config":` + config + `,"monitor":` + monitor + `,"status":` + status + `}}`}
		result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "n1"})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	// The null maps of a configuration with no resource are left out here:
	// this test is about the fields beside.
	config := strings.NewReplacer(`"resource":null,`, "", `"subset":null,`, "").Replace(om303Config)
	result := read(config, om303Monitor, om303Status)
	if strings.Join(result.Config.DRPNodes, ",") != "n9,n8" {
		t.Errorf("drpnodes %v, want the order of the configuration", result.Config.DRPNodes)
	}
	if schedule := result.Config.Schedules[0]; len(schedule.On) != 1 || schedule.On[0] != "NetworkPeersUpdated,name=backend1" || schedule.Pace != "@30s" || !schedule.OneInstance {
		t.Errorf("schedule %+v", schedule)
	}
	if len(result.Monitor.Issues) != 1 || !strings.HasPrefix(result.Monitor.Issues[0], "purged at T") {
		t.Errorf("issues %v", result.Monitor.Issues)
	}
	status := result.Status
	if status.StatusGroup["ip"] != "up" || status.StatusGroup["sync"] != "warn" || status.ConfigCsum != "c0" || status.RPOBreachedAt == nil || *status.RPOBreachedAt != om303At {
		t.Errorf("status %+v", status)
	}
	if status.Usage == nil || status.Usage.Used != 512 || status.Usage.Size != 1024 || *status.Usage.MeasuredAt != om303At {
		t.Errorf("usage %+v", status.Usage)
	}
	if rpo := status.Resources["sync#1"].RPOBreachedAt; rpo == nil || *rpo != om303At {
		t.Errorf("rpo of the resource %v", rpo)
	}

	// A daemon that publishes none of them gives none of them.
	old := read(`{"csum":"c1","priority":0,"scope":["n1"]}`, "null", `{"avail":"up","overall":"up","provisioned":"true","resources":{"ip#1":{"type":"ip.host","label":"l","status":"up","provisioned":{"state":"true"}}}}`)
	encoded, _ := json.Marshal(old)
	for _, name := range []string{"drpnodes", "issues", "status_group", "config_csum", "usage", "rpo_breached_at"} {
		if strings.Contains(string(encoded), `"`+name+`"`) {
			t.Errorf("%s given for a daemon that does not: %s", name, encoded)
		}
	}
}

func TestTheListsGiveTheFieldsOfOm303(t *testing.T) {
	ctx := context.Background()
	service := func(path string, query url.Values, payload string) *Service {
		return New(&recordingJSONGetter{t: t, path: path, query: query, payload: payload})
	}
	object := url.Values{"path": {"prod/svc/app"}}
	meta := `{"meta":{"node":"n1","object":"prod/svc/app","rid":"sync#1"},"data":`

	instances, err := service("/api/instance", object, `{"items":[`+meta+`{"monitor":`+om303Monitor+`,"status":`+om303Status+`}},{"meta":{"node":"n2","object":"prod/svc/app"},"data":{"monitor":{"state":"idle"},"status":{"avail":"up","stopped_at":"0001-01-01T00:00:00Z"}}}]}`).
		ListObjectInstances(ctx, ListObjectInstancesOptions{Path: "prod/svc/app"})
	if err != nil {
		t.Fatal(err)
	}
	if first := instances.Instances[0]; first.StoppedAt != om303At || len(first.Issues) != 1 {
		t.Errorf("instance %+v", first)
	}
	if second := instances.Instances[1]; second.StoppedAt != "" || second.Issues != nil {
		t.Errorf("instance neither stopped nor with issues %+v", second)
	}

	resources, err := service("/api/resource", object, `{"items":[`+meta+`{"status":`+om303Resource+`}}]}`).
		ListObjectResources(ctx, ListObjectResourcesOptions{Path: "prod/svc/app"})
	if err != nil {
		t.Fatal(err)
	}
	if resource := resources.Resources[0]; !resource.StatusFlags.Stopped || resource.RPOBreachedAt != om303At {
		t.Errorf("resource %+v", resource)
	}

	schedules, err := service("/api/node/name/n1/schedule", url.Values{}, `{"kind":"ScheduleList","items":[{"kind":"ScheduleItem","meta":{"node":"n1"},"data":`+om303Schedule+`,"reason":"runs on n2"}}]}`).
		ListSchedules(ctx, ListSchedulesOptions{Scope: ScheduleScopeNode, Node: "n1"})
	if err != nil {
		t.Fatal(err)
	}
	if schedule := schedules.Schedules[0]; schedule.Scheduled || len(schedule.On) != 1 || schedule.Pace != "@30s" || !schedule.OneInstance || schedule.Reason != "runs on n2" {
		t.Errorf("schedule %+v", schedule)
	}

	volumes, err := service("/api/pool/volume", url.Values{}, `{"items":[{"path":"prod/vol/a","pool":"p1","size":1,"nodes":["n2","n1"]},{"path":"prod/vol/b","pool":"p1","size":1}]}`).
		ListPoolVolumes(ctx, ListPoolVolumesOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(volumes.Volumes[0].Nodes, ",") != "n1,n2" || len(volumes.Volumes[1].Nodes) != 0 {
		t.Errorf("volumes %+v", volumes.Volumes)
	}

	snapshots, err := service("/api/node/name/n1/instance/path/prod/svc/app/sync/snapshots", url.Values{"rid": {"sync"}}, `{"items":[`+meta+`{"rid":"sync#1","id":"a","created_at":"`+om303At+`","node":"n1","members":[],"location":"l","cluster":"c1","protected":true,"note":"before the upgrade"}}]}`).
		ListInstanceSyncSnapshots(ctx, ListInstanceSyncSnapshotsOptions{Path: "prod/svc/app", Node: "n1"})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot := snapshots.Snapshots[0]; snapshot.Cluster != "c1" || !snapshot.Protected || snapshot.Note != "before the upgrade" {
		t.Errorf("snapshot %+v", snapshot)
	}
}

func TestGetObjectStatusGivesTheFlexAndTheVolume(t *testing.T) {
	read := func(path, data string) ObjectStatus {
		t.Helper()
		client := &recordingJSONGetter{t: t, path: "/api/object", query: url.Values{"path": {path}}, payload: `{"items":[{"meta":{"object":"` + path + `"},"data":` + data + `}]}`}
		result, err := New(client).GetObjectStatus(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	flex := read("prod/svc/app", `{"avail":"up","topology":"flex","flex":{"target":2,"min":1,"max":3}}`)
	if flex.Flex == nil || *flex.Flex.Target != 2 || *flex.Flex.Min != 1 || *flex.Flex.Max != 3 || flex.Volume != nil {
		t.Errorf("flex %+v, volume %+v", flex.Flex, flex.Volume)
	}
	vol := read("prod/vol/data", `{"avail":"up","topology":"failover","pool":"p1","size":1024,"used":0}`)
	if vol.Flex != nil || vol.Volume == nil || vol.Volume.Pool != "p1" || vol.Volume.SizeBytes != 1024 || vol.Volume.UsedBytes == nil || *vol.Volume.UsedBytes != 0 {
		t.Errorf("flex %+v, volume %+v", vol.Flex, vol.Volume)
	}
	if vol := read("prod/vol/data", `{"avail":"up","pool":"p1","size":1024}`); vol.Volume.UsedBytes != nil {
		t.Errorf("a volume not measured is given as empty")
	}
}

func TestClusterStatusGivesTheIssuesAndTheCollectorUnreachable(t *testing.T) {
	issues, _ := json.Marshal([]string{strings.Repeat("é", 600), "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"})
	client := &fakeJSONGetter{t: t, payload: `{"cluster":{"node":{"n1":{
		"instance":{"prod/svc/app":{"monitor":{"state":"idle","issues":` + string(issues) + `}},"prod/svc/web":{"monitor":{"state":"idle"}}},
		"daemon":{"collector":{"url":"https://c/","speaker":"n1","unreachable_since":"` + om303At + `"}}
	}},"object":{"prod/svc/app":{"avail":"down"},"prod/svc/web":{"avail":"up"}}}}`}
	result, err := New(client).GetClusterStatus(context.Background(), GetClusterStatusOptions{})
	if err != nil {
		t.Fatal(err)
	}
	app, web := result.Objects.Items[0], result.Objects.Items[1]
	if app.InstanceMonitorsTotal != 1 || app.InstanceMonitors[0].State != "idle" || len(app.InstanceMonitors[0].Issues) != maxInstanceIssues || len([]rune(app.InstanceMonitors[0].Issues[0])) != maxInstanceIssueRunes {
		t.Errorf("instance idle with issues %+v", app.InstanceMonitors)
	}
	if web.InstanceMonitorsTotal != 0 {
		t.Errorf("instance idle without issue listed: %+v", web.InstanceMonitors)
	}
}

func TestGetNodeStatusGivesTheCollectorUnreachable(t *testing.T) {
	for payload, want := range map[string]string{
		`"speaker":"n1","unreachable_since":"` + om303At + `"`: "n1 " + om303At,
		`"speaker":"n2"`:    "n2 ",
		`"state":"running"`: " ",
	} {
		var raw clusterNodeDaemon
		if err := json.Unmarshal([]byte(`{"collector":{"url":"https://c/",`+payload+`}}`), &raw); err != nil {
			t.Fatal(err)
		}
		collector := daemonSubsystems(raw).Collector
		if got := collector.Speaker + " " + collector.UnreachableSince; got != want {
			t.Errorf("collector %q, want %q", got, want)
		}
	}
}
