package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestListObjectResources(t *testing.T) {
	client := &recordingJSONGetter{
		t:     t,
		path:  "/api/resource",
		query: url.Values{"path": {"prod/svc/mysql"}, "node": {"node-a"}},
		payload: `{
			"kind": "ResourceList",
			"items": [
				{"meta": {"node": "node-a", "object": "prod/svc/mysql", "rid": "ip#1"}, "data": {
					"config": {"is_disabled": true, "is_monitored": true, "is_standby": false},
					"monitor": {"restart": {"remaining": 2, "last_at": "2026-07-15T10:00:00Z"}},
					"status": {"type": "ip.host", "label": "192.0.2.10", "status": "down", "disable": false,
						"monitor": false, "optional": true, "standby": true, "encap": true,
						"provisioned": {"state": "true", "mtime": "2026-07-15T09:00:00Z"},
						"tags": ["front", "critical"], "log": [{"level": "error", "message": "address not available"}]}
				}}
			]
		}`,
	}

	result, err := New(client).ListObjectResources(context.Background(), ListObjectResourcesOptions{
		Path: "prod/svc/mysql", Node: " node-a ", Limit: 100,
	})
	if err != nil {
		t.Fatalf("list object resources: %v", err)
	}
	if result.Total != 1 || result.Count != 1 || result.Truncated {
		t.Fatalf("got unexpected resource list %+v", result)
	}
	resource := result.Resources[0]
	if resource.RID != "ip#1" || resource.Status != "down" || resource.RestartRemaining != 2 {
		t.Errorf("got unexpected resource %+v", resource)
	}
	if resource.ConfigFlags == nil || !resource.ConfigFlags.IsDisabled || !resource.ConfigFlags.IsMonitored || resource.ConfigFlags.IsStandby {
		t.Errorf("got unexpected config flags %+v", resource.ConfigFlags)
	}
	if resource.StatusFlags == nil || resource.StatusFlags.Disable || resource.StatusFlags.Monitor || !resource.StatusFlags.Optional || !resource.StatusFlags.Standby || !resource.StatusFlags.Encap {
		t.Errorf("got unexpected status flags %+v", resource.StatusFlags)
	}
	if len(resource.Logs) != 1 || resource.Logs[0].Message != "address not available" {
		t.Errorf("got unexpected resource logs %+v", resource.Logs)
	}
	if len(resource.Tags) != 2 || resource.Tags[0] != "critical" {
		t.Errorf("got unsorted resource tags %+v", resource.Tags)
	}
}

func TestListObjectResourcesPreservesMissingFlagSources(t *testing.T) {
	client := &recordingJSONGetter{
		t:     t,
		path:  "/api/resource",
		query: url.Values{"path": {"prod/svc/mysql"}},
		payload: `{"items":[
			{"meta":{"node":"node-a","object":"prod/svc/mysql","rid":"app#config-only"},"data":{"config":{"is_disabled":false,"is_monitored":true,"is_standby":false}}},
			{"meta":{"node":"node-a","object":"prod/svc/mysql","rid":"app#status-only"},"data":{"status":{"disable":true,"monitor":false,"optional":false,"standby":true,"encap":false}}}
		]}`,
	}
	result, err := New(client).ListObjectResources(context.Background(), ListObjectResourcesOptions{Path: "prod/svc/mysql"})
	if err != nil {
		t.Fatalf("list object resources: %v", err)
	}
	if result.Count != 2 {
		t.Fatalf("resources = %+v", result.Resources)
	}
	configOnly := result.Resources[0]
	statusOnly := result.Resources[1]
	if configOnly.ConfigFlags == nil || configOnly.StatusFlags != nil {
		t.Errorf("config-only flag sources = %+v", configOnly)
	}
	if statusOnly.ConfigFlags != nil || statusOnly.StatusFlags == nil || !statusOnly.StatusFlags.Disable || !statusOnly.StatusFlags.Standby {
		t.Errorf("status-only flag sources = %+v", statusOnly)
	}
}

func TestListObjectResourcesRejectsInvalidCursorBeforeDaemonCall(t *testing.T) {
	client := &recordingJSONGetter{t: t}
	_, err := New(client).ListObjectResources(context.Background(), ListObjectResourcesOptions{Path: "prod/svc/mysql", Cursor: "not-base64!"})
	if err == nil {
		t.Fatal("expected invalid cursor error")
	}
	if client.calls != 0 {
		t.Fatalf("got %d daemon calls, want 0", client.calls)
	}
}

// A resource tells what would refuse its start on its node, and the error of
// the configuration its undef status is due to; one with neither tells none.
func TestListObjectResourcesGivesStartBlockersAndConfigErrors(t *testing.T) {
	client := &recordingJSONGetter{
		t:     t,
		path:  "/api/resource",
		query: url.Values{"path": {"prod/svc/db"}},
		payload: `{"items":[
			{"meta":{"node":"node-b","object":"prod/svc/db","rid":"disk#1"},"data":{"status":{"type":"disk.drbd","status":"stdby up",
				"start_blocker":{"reason":"drbd r0 disk Outdated","resync":true,"path":"prod/vol/data"}}}},
			{"meta":{"node":"node-b","object":"prod/svc/db","rid":"disk#2"},"data":{"status":{"type":"disk.drbd","status":"stdby up",
				"start_blocker":{"reason":"drbd r1 disk Diskless"}}}},
			{"meta":{"node":"node-b","object":"prod/svc/db","rid":"fs#1"},"data":{"status":{"type":"fs.ext4","status":"undef",
				"config_error":"dev /dev/drbd0 is held by test/svc/other"}}},
			{"meta":{"node":"node-b","object":"prod/svc/db","rid":"ip#1"},"data":{"status":{"type":"ip.host","status":"up"}}},
			{"meta":{"node":"node-b","object":"prod/svc/db","rid":"volume#1"},"data":{"status":{"type":"volume","status":"stdby up",
				"start_blocker":{"reason":"prod/vol/data disk#1: drbd r0 disk Diskless","path":"prod/vol/data"}}}}
		]}`,
	}
	result, err := New(client).ListObjectResources(context.Background(), ListObjectResourcesOptions{Path: "prod/svc/db"})
	if err != nil {
		t.Fatalf("list object resources: %v", err)
	}
	if result.Count != 5 {
		t.Fatalf("resources = %+v", result.Resources)
	}
	if volume := result.Resources[4]; volume.StartBlocker == nil || *volume.StartBlocker != (ResourceStartBlocker{Reason: "prod/vol/data disk#1: drbd r0 disk Diskless", Path: "prod/vol/data"}) {
		t.Errorf("volume#1 = %+v, want blocked in prod/vol/data, no resync lifting it", volume)
	}
	resync, noResync, config, none := result.Resources[0], result.Resources[1], result.Resources[2], result.Resources[3]
	if resync.StartBlocker == nil || *resync.StartBlocker != (ResourceStartBlocker{Reason: "drbd r0 disk Outdated", Resync: true, Path: "prod/vol/data"}) || resync.ConfigError != "" {
		t.Errorf("disk#1 = %+v, want blocked, a standby start of prod/vol/data lifting it", resync)
	}
	if noResync.StartBlocker == nil || *noResync.StartBlocker != (ResourceStartBlocker{Reason: "drbd r1 disk Diskless"}) {
		t.Errorf("disk#2 = %+v, want blocked, no resync lifting it", noResync)
	}
	if config.StartBlocker != nil || config.ConfigError != "dev /dev/drbd0 is held by test/svc/other" {
		t.Errorf("fs#1 = %+v, want the configuration error", config)
	}
	encoded, err := json.Marshal(none)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if none.StartBlocker != nil || strings.Contains(string(encoded), "start_blocker") || strings.Contains(string(encoded), "config_error") {
		t.Errorf("ip#1 = %s, want neither field", encoded)
	}
	encoded, err = json.Marshal(noResync)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(encoded), `"start_blocker":{"reason":"drbd r1 disk Diskless","resync":false}`) {
		t.Errorf("disk#2 = %s, want resync false and no path", encoded)
	}
}

// A resource tells what it holds, as configured and, its block devices, as
// found running, by class code, values sorted, whether it is shared, the
// objects it uses and whether its status reads the peers; one with none of
// them tells none.
func TestListObjectResourcesGivesWhatAResourceHolds(t *testing.T) {
	client := &recordingJSONGetter{
		t:     t,
		path:  "/api/resource",
		query: url.Values{"path": {"prod/svc/db"}},
		payload: `{"items":[
			{"meta":{"node":"node-a","object":"prod/svc/db","rid":"fs#1"},"data":{
				"config":{"is_disabled":false,"is_monitored":true,"is_standby":false,"is_shared":true,
					"holds":{"mnt":["/srv/b","/srv/a"]},"uses":["prod/vol/data","prod/cfg/app"]},
				"status":{"type":"fs.ext4","status":"up","holds":{"bdev":["/dev/sdc","/dev/sdb"]},"depends_on_peers":true}}},
			{"meta":{"node":"node-a","object":"prod/svc/db","rid":"ip#1"},"data":{
				"config":{"is_disabled":false,"is_monitored":true,"is_standby":false},"status":{"type":"ip.host","status":"up"}}}
		]}`,
	}
	result, err := New(client).ListObjectResources(context.Background(), ListObjectResourcesOptions{Path: "prod/svc/db"})
	if err != nil {
		t.Fatalf("list object resources: %v", err)
	}
	fs, ip := result.Resources[0], result.Resources[1]
	if !fs.ConfigFlags.IsShared || !reflect.DeepEqual(fs.ConfiguredHolds, map[string][]string{"mnt": {"/srv/a", "/srv/b"}}) ||
		!reflect.DeepEqual(fs.Uses, []string{"prod/cfg/app", "prod/vol/data"}) {
		t.Errorf("fs#1 configuration = %+v %+v %+v", fs.ConfigFlags, fs.ConfiguredHolds, fs.Uses)
	}
	if !reflect.DeepEqual(fs.Holds, map[string][]string{"bdev": {"/dev/sdb", "/dev/sdc"}}) || !fs.StatusFlags.DependsOnPeers || fs.HoldsTruncated || fs.UsesTruncated {
		t.Errorf("fs#1 status = %+v %+v", fs.Holds, fs.StatusFlags)
	}
	encoded, err := json.Marshal(ip)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, field := range []string{"is_shared", "holds", `"uses"`, "depends_on_peers", "truncated\":true"} {
		if strings.Contains(string(encoded), field) {
			t.Errorf("ip#1 = %s, holds %s", encoded, field)
		}
	}
}

// What a resource holds and uses is bounded as get_instance_status bounds
// it, and said so.
func TestListObjectResourcesBoundsWhatAResourceHolds(t *testing.T) {
	var classes, values, uses []string
	for n := range 21 {
		classes = append(classes, fmt.Sprintf(`"c%02d":["v"]`, n))
	}
	for n := range 101 {
		values = append(values, fmt.Sprintf(`"/dev/d%03d"`, 100-n))
	}
	for n := range 201 {
		uses = append(uses, fmt.Sprintf(`"prod/cfg/c%03d"`, 200-n))
	}
	for name, test := range map[string]struct {
		config, status       string
		holds, usesTruncated bool
	}{
		"classes": {config: `"holds":{` + strings.Join(classes, ",") + `}`, holds: true},
		"values":  {status: `"holds":{"bdev":[` + strings.Join(values, ",") + `]}`, holds: true},
		"long":    {status: `"holds":{"bdev":["/` + strings.Repeat("x", 1100) + `"]}`, holds: true},
		"uses":    {config: `"uses":[` + strings.Join(uses, ",") + `]`, usesTruncated: true},
	} {
		t.Run(name, func(t *testing.T) {
			config, status := `"is_disabled":false,"is_monitored":true,"is_standby":false`, `"type":"fs.ext4","status":"up"`
			if test.config != "" {
				config += "," + test.config
			}
			if test.status != "" {
				status += "," + test.status
			}
			client := &recordingJSONGetter{
				t: t, path: "/api/resource", query: url.Values{"path": {"prod/svc/db"}},
				payload: `{"items":[{"meta":{"node":"node-a","object":"prod/svc/db","rid":"fs#1"},"data":{"config":{` + config + `},"status":{` + status + `}}}]}`,
			}
			result, err := New(client).ListObjectResources(context.Background(), ListObjectResourcesOptions{Path: "prod/svc/db"})
			if err != nil {
				t.Fatalf("list object resources: %v", err)
			}
			r := result.Resources[0]
			if r.HoldsTruncated != test.holds || r.UsesTruncated != test.usesTruncated {
				t.Fatalf("holds truncated %v, uses truncated %v", r.HoldsTruncated, r.UsesTruncated)
			}
			switch name {
			case "classes":
				if len(r.ConfiguredHolds) != 20 || r.ConfiguredHolds["c20"] != nil {
					t.Errorf("classes = %d", len(r.ConfiguredHolds))
				}
			case "values":
				if len(r.Holds["bdev"]) != 100 || r.Holds["bdev"][0] != "/dev/d000" || r.Holds["bdev"][99] != "/dev/d099" {
					t.Errorf("values = %d, from %q", len(r.Holds["bdev"]), r.Holds["bdev"][0])
				}
			case "long":
				if value := r.Holds["bdev"][0]; len([]rune(value)) != 1024 || !strings.HasSuffix(value, "…") {
					t.Errorf("value of %d code points", len([]rune(value)))
				}
			case "uses":
				if len(r.Uses) != 200 || r.Uses[0] != "prod/cfg/c000" || r.Uses[199] != "prod/cfg/c199" {
					t.Errorf("uses = %d, from %q", len(r.Uses), r.Uses[0])
				}
			}
		})
	}
}

func TestListObjectResourcesGivesTheStopAndTheRPO(t *testing.T) {
	resources, err := New(&recordingJSONGetter{t: t, path: "/api/resource", query: url.Values{"path": {"prod/svc/app"}}, payload: `{"items":[{"meta":{"node":"n1","object":"prod/svc/app","rid":"sync#1"},"data":{"status":` + daemonResourceJSON + `}}]}`}).
		ListObjectResources(context.Background(), ListObjectResourcesOptions{Path: "prod/svc/app"})
	if err != nil {
		t.Fatal(err)
	}
	if resource := resources.Resources[0]; !resource.StatusFlags.Stopped || resource.RPOBreachedAt != daemonAtJSON {
		t.Errorf("resource %+v", resource)
	}
}
