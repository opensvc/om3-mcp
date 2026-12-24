package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

const instanceStatusPayload = `{
	"kind":"InstanceItem",
	"meta":{"node":"node-a","object":"prod/svc/app"},
	"data":{
		"config":{
			"csum":"test-checksum","priority":50,"scope":["node-b","node-a"],
			"updated_at":"2026-09-28T11:40:57.064043402+02:00",
			"claims":{"cpu":-1,"memory":9007199254740993},"subsets":{},
			"resources":{"app#1":{"is_disabled":false,"is_monitored":false,"is_standby":false,"restart_delay":500000000}},
			"unknown_private_field":"must-not-survive"
		},
		"monitor":{
			"global_expect":"none","global_expect_options":null,"local_expect":"none",
			"is_leader":true,"is_ha_leader":false,"orchestration_is_done":false,
			"orchestration_id":"00000000-0000-0000-0000-000000000000",
			"session_id":"00000000-0000-0000-0000-000000000000","state":"future-state","preserved":false
		},
		"status":{
			"avail":" stdby UP ","overall":"up","provisioned":"n/a","frozen_at":null,"last_started_at":null,
			"resources":{"app#1":{
				"type":"app.forking","label":"worker","status":"n/a","disable":true,"monitor":false,
				"provisioned":{"state":"n/a","mtime":null},
				"info":{"large":9007199254740993,"zero":0,"empty":"","false":false,"null":null,"nested":{"values":[false,1.25,"x"]}}
			}}
		}
	}
}`

func TestGetInstanceStatus(t *testing.T) {
	client := &recordingJSONGetter{
		t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: instanceStatusPayload,
	}
	service := New(client)
	service.now = func() time.Time { return time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC) }

	result, err := service.GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: " prod/svc/app ", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance status: %v", err)
	}
	if client.calls != 1 {
		t.Errorf("got %d daemon calls, want one passive read", client.calls)
	}
	if result.Node != "node-a" || result.Object.Path != "prod/svc/app" || result.Object.Namespace != "prod" || result.Object.Kind != "svc" || result.Object.Name != "app" {
		t.Fatalf("unexpected instance identity: node=%q object=%+v", result.Node, result.Object)
	}
	if result.Config == nil || result.Monitor == nil || result.Status == nil {
		t.Fatalf("missing published blocks: %+v", result)
	}
	if result.Config.Checksum != "test-checksum" || result.Config.Claims["memory"] != 9007199254740993 || result.Config.Claims["cpu"] != -1 {
		t.Errorf("unexpected checksum or compute claims: %+v", result.Config)
	}
	if !reflect.DeepEqual(result.Config.Scope, []string{"node-b", "node-a"}) || result.Status.Availability != " stdby UP " || result.Monitor.State != "future-state" {
		t.Errorf("changed placement order or exact state values: %+v", result)
	}
	configuration := result.Config.Resources["app#1"]
	resource := result.Status.Resources["app#1"]
	if configuration.RestartDelay == nil || *configuration.RestartDelay != 500000000 || configuration.IsDisabled || resource.Disable == nil || !*resource.Disable || resource.Monitor == nil || *resource.Monitor {
		t.Errorf("unexpected resource configuration or status flags: config=%+v status=%+v", configuration, resource)
	}
	if result.Status.FrozenAt != nil || result.Status.LastStartedAt != nil || resource.Provisioned.Mtime != nil || result.Monitor.OrchestrationID != "00000000-0000-0000-0000-000000000000" {
		t.Errorf("changed nullable dates or zero UUID: %+v", result)
	}
	if result.Truncated || result.Truncations == nil || len(result.Truncations) != 0 {
		t.Errorf("unexpected truncation metadata: %+v", result)
	}
	if result.Provenance.Source != provenanceSourceOpenSVCDaemon || result.Provenance.ObservedAt != "2026-09-29T10:00:00Z" {
		t.Errorf("unexpected provenance: %+v", result.Provenance)
	}

	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal instance status: %v", err)
	}
	for _, want := range []string{`"csum":"test-checksum"`, `"preserved":false`, `"large":9007199254740993`, `"zero":0`, `"empty":""`, `"false":false`, `"null":null`, `"subsets":{}`} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("output missing %s: %s", want, encoded)
		}
	}
	for _, notWant := range []string{"must-not-survive", `"checksum":`, `"is_preserved":`, `"frozen_scope":`, `"start_blocker":`, `"config_error":`, `"state_reason":`} {
		if strings.Contains(string(encoded), notWant) {
			t.Errorf("output contains unexpected field or value %q", notWant)
		}
	}
}

func TestGetInstanceStatusAllowsUnpublishedBlocksAndNonActorConfig(t *testing.T) {
	tests := map[string]string{
		"absent": `{"config":{"csum":"test-checksum","priority":0,"scope":[],"updated_at":null}}`,
		"null":   `{"config":{"csum":"test-checksum","priority":0,"scope":[],"updated_at":null},"monitor":null,"status":null}`,
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			client := &recordingJSONGetter{
				t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{},
				payload: `{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":` + data + `}`,
			}
			result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
			if err != nil {
				t.Fatalf("get instance with unpublished blocks: %v", err)
			}
			if result.Monitor != nil || result.Status != nil || result.Config.Resources != nil || result.Config.Scope == nil {
				t.Errorf("unexpected unpublished blocks or empty scope: %+v", result)
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{`"monitor":null`, `"status":null`, `"scope":[]`} {
				if !strings.Contains(string(encoded), want) {
					t.Errorf("output missing %s: %s", want, encoded)
				}
			}
		})
	}
}

// The configuration of an object holding keys tells what it is, as the
// object status does, the URL of a store without its credentials, redacted
// before it is bounded, and the bounds reported in truncations.
func TestGetInstanceStatusTellsWhatAnObjectHoldingKeysIs(t *testing.T) {
	var many []string
	for i := range 101 {
		many = append(many, fmt.Sprintf(`"ns%03d"`, 100-i))
	}
	for _, test := range []struct {
		name, path, config string
		want, absent       []string
	}{
		{name: "store", path: "system/store/backup",
			config: `"datastore":{"keys":2,"size":200,"share":["prod","dev"]},"store":{"type":"plakar","url":"s3://AKIA:secret@s3.example/bucket?token=t0k3n#f7x9"}`,
			want:   []string{`"datastore":{"keys":2,"size":200,"share":["dev","prod"]}`, `"store":{"type":"plakar","url":"s3://s3.example/bucket","userinfo_redacted":true,"query_redacted":true,"fragment_redacted":true}`, `"truncated":false`},
			absent: []string{"secret", "t0k3n", "f7x9", "AKIA", `"registry"`, "url_unreadable"}},
		{name: "credentials past the bound", path: "system/store/long",
			config: `"store":{"type":"plakar","url":"s3://u:` + strings.Repeat("p", 1100) + `@s3.example/bucket"}`,
			want:   []string{`"url":"s3://s3.example/bucket","userinfo_redacted":true`}, absent: []string{"ppp"}},
		{name: "unreadable", path: "system/store/scp",
			config: `"store":{"type":"plakar","url":"backup:hunter2@sftp.example:/srv/plakar"}`,
			want:   []string{`"store":{"type":"plakar","url":"…","url_unreadable":true}`}, absent: []string{"hunter2"}},
		{name: "long URL and type", path: "system/store/deep",
			config: `"store":{"type":"` + strings.Repeat("t", 2000) + `","url":"/` + strings.Repeat("d", 5000) + `"}`,
			want: []string{`"url":"/` + strings.Repeat("d", 1022) + `…"`, `"type":"` + strings.Repeat("t", 1023) + `…"`,
				`{"path":"/config/store/type","kind":"text","original_count":2000,"returned_count":1024}`, `{"path":"/config/store/url","kind":"text","original_count":5001,"returned_count":1024}`}},
		{name: "registry", path: "system/registry/hub",
			config: `"datastore":{"keys":1,"size":80},"registry":{"server":"` + strings.Repeat("s", 3000) + `","username":"puller"}`,
			want:   []string{`"registry":{"server":"` + strings.Repeat("s", 1023) + `…","username":"puller"}`, `{"path":"/config/registry/server","kind":"text","original_count":3000,"returned_count":1024}`},
			absent: []string{`"store"`}},
		{name: "share cut", path: "prod/cfg/app",
			config: `"datastore":{"keys":1,"size":5,"share":[` + strings.Join(many, ",") + `]}`,
			want:   []string{`"share":["ns000","ns001",`, `"ns099"]}`, `"path":"/config/datastore/share"`}, absent: []string{`"ns100"`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &recordingJSONGetter{
				t: t, path: "/api/node/name/node-a/instance/path/" + test.path, query: url.Values{},
				payload: `{"kind":"InstanceItem","meta":{"node":"node-a","object":"` + test.path + `"},"data":{"config":{"csum":"c","priority":0,"scope":["node-a"],"updated_at":null,` + test.config + `}}}`,
			}
			result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: test.path, Node: "node-a"})
			if err != nil {
				t.Fatalf("get instance status: %v", err)
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range test.want {
				if !strings.Contains(string(encoded), want) {
					t.Errorf("missing %s: %.800s", want, encoded)
				}
			}
			for _, absent := range test.absent {
				if strings.Contains(string(encoded), absent) {
					t.Errorf("unexpected %s: %.800s", absent, encoded)
				}
			}
		})
	}
}

func TestGetInstanceStatusNormalizesNestedDates(t *testing.T) {
	client := &recordingJSONGetter{
		t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{},
		payload: `{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{
			"config":{"csum":"test-checksum","priority":0,"scope":[],"updated_at":"2026-09-28T11:40:57.064043402+02:00"},
			"monitor":{
				"global_expect":"none","local_expect":"none","is_leader":false,"is_ha_leader":false,
				"orchestration_id":"zero","orchestration_is_done":false,"session_id":"zero","state":"idle","preserved":false,
				"global_expect_options":{"config_updated_at":"0001-01-01T00:00:00Z"},
				"resources":{"app#1":{"restart":{"remaining":0,"last_at":"0001-01-01T00:00:00Z"}}}
			},
			"status":{
				"avail":"down","overall":"down","provisioned":"n/a","stopped_at":"0001-01-01T00:00:00Z",
				"running":[{"rid":"app#1","session_id":"zero","pid":0,"at":null}],
				"resources":{"app#1":{"type":"app.forking","label":"worker","status":"n/a",
					"provisioned":{"state":"n/a","mtime":"0001-01-01T00:00:00Z"},
					"files":[{"name":"/test","csum":"file-checksum","mtime":"0001-01-01T00:00:00Z","ingest":false}]
				}}
			}
		}}`,
	}
	result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance with nested dates: %v", err)
	}
	restart := result.Monitor.Resources["app#1"].Restart
	if restart == nil || restart.LastAt != nil || restart.Remaining == nil || *restart.Remaining != 0 {
		t.Errorf("unexpected restart facts: %+v", restart)
	}
	if len(result.Status.Running) != 1 || result.Status.Running[0].At != nil {
		t.Errorf("unexpected running action: %+v", result.Status.Running)
	}
	resource := result.Status.Resources["app#1"]
	if result.Status.StoppedAt != nil || resource.Provisioned.Mtime != nil || len(resource.Files) != 1 || resource.Files[0].Mtime != nil {
		t.Errorf("nested zero dates not normalized: %+v", result.Status)
	}
	options, err := json.Marshal(result.Monitor.GlobalExpectOptions)
	if err != nil || string(options) != `{"config_updated_at":null}` {
		t.Errorf("monitor options = %s, err=%v", options, err)
	}
	if result.Config.UpdatedAt == nil || *result.Config.UpdatedAt != "2026-09-28T11:40:57.064043402+02:00" {
		t.Errorf("changed timestamp precision or offset: %+v", result.Config)
	}
}

func TestGetInstanceStatusRejectsInvalidInputsBeforeDaemonCall(t *testing.T) {
	tests := map[string]GetInstanceStatusOptions{
		"missing path":        {Node: "node-a"},
		"blank path":          {Path: " ", Node: "node-a"},
		"long path":           {Path: strings.Repeat("x", maxObjectSelectorLength+1), Node: "node-a"},
		"empty component":     {Path: "prod//app", Node: "node-a"},
		"too many components": {Path: "prod/svc/app/extra", Node: "node-a"},
		"missing node":        {Path: "prod/svc/app"},
		"local alias":         {Path: "prod/svc/app", Node: "_"},
		"node selector":       {Path: "prod/svc/app", Node: "node*"},
		"multiple nodes":      {Path: "prod/svc/app", Node: "node-a,node-b"},
		"node path":           {Path: "prod/svc/app", Node: "../node-a"},
		"spaced node":         {Path: "prod/svc/app", Node: " node-a"},
		"long node":           {Path: "prod/svc/app", Node: strings.Repeat("n", 256)},
	}
	for name, options := range tests {
		t.Run(name, func(t *testing.T) {
			client := &recordingJSONGetter{t: t}
			if _, err := New(client).GetInstanceStatus(context.Background(), options); err == nil {
				t.Fatal("expected validation error")
			}
			if client.calls != 0 {
				t.Errorf("got %d daemon calls, want 0", client.calls)
			}
		})
	}
}

func TestGetInstanceStatusRejectsMalformedDaemonData(t *testing.T) {
	tests := map[string]string{
		"invalid JSON":           `{`,
		"null data":              `{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":null}`,
		"missing config":         `{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{}}`,
		"null config":            `{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{"config":null}}`,
		"unexpected kind":        strings.Replace(instanceStatusPayload, `"kind":"InstanceItem"`, `"kind":"InstanceList"`, 1),
		"unexpected node":        strings.Replace(instanceStatusPayload, `"node":"node-a"`, `"node":"node-b"`, 1),
		"unexpected object":      strings.Replace(instanceStatusPayload, `"object":"prod/svc/app"`, `"object":"prod/svc/other"`, 1),
		"missing checksum":       strings.Replace(instanceStatusPayload, `"csum":"test-checksum",`, "", 1),
		"wrong scope":            strings.Replace(instanceStatusPayload, `"scope":["node-b","node-a"]`, `"scope":"node-a"`, 1),
		"null scope":             strings.Replace(instanceStatusPayload, `"scope":["node-b","node-a"]`, `"scope":null`, 1),
		"fractional integer":     strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":1.5`, 1),
		"overflow integer":       strings.Replace(instanceStatusPayload, `"memory":9007199254740993`, `"memory":9223372036854775808`, 1),
		"missing monitor state":  strings.Replace(instanceStatusPayload, `"state":"future-state",`, "", 1),
		"invalid date":           strings.Replace(instanceStatusPayload, `"updated_at":"2026-09-28T11:40:57.064043402+02:00"`, `"updated_at":"not-a-date"`, 1),
		"invalid options":        strings.Replace(instanceStatusPayload, `"global_expect_options":null`, `"global_expect_options":[]`, 1),
		"wrong resource flag":    strings.Replace(instanceStatusPayload, `"is_disabled":false`, `"is_disabled":"false"`, 1),
		"missing resource type":  strings.Replace(instanceStatusPayload, `"type":"app.forking",`, "", 1),
		"invalid resources":      `{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{"config":{"csum":"test","priority":0,"scope":[],"resources":[]}}}`,
		"blocker of no reason":   strings.Replace(instanceStatusPayload, `"type":"app.forking",`, `"type":"app.forking","start_blocker":{"resync":true},`, 1),
		"blocker of a text":      strings.Replace(instanceStatusPayload, `"type":"app.forking",`, `"type":"app.forking","start_blocker":"blocked",`, 1),
		"wrong config error":     strings.Replace(instanceStatusPayload, `"type":"app.forking",`, `"type":"app.forking","config_error":{},`, 1),
		"wrong frozen scope":     strings.Replace(instanceStatusPayload, `"frozen_at":null,`, `"frozen_at":null,"frozen_scope":1,`, 1),
		"wrong state reason":     strings.Replace(instanceStatusPayload, `"state":"future-state"`, `"state":"future-state","state_reason":[]`, 1),
		"wrong start timeout":    strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"start_timeout":"90s"`, 1),
		"datastore of no keys":   strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"datastore":{"size":10}`, 1),
		"datastore of no size":   strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"datastore":{"keys":1}`, 1),
		"store of no type":       strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"store":{"url":"/srv"}`, 1),
		"store of a number URL":  strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"store":{"type":"plakar","url":1}`, 1),
		"registry of no server":  strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"registry":{"username":"u"}`, 1),
		"store of no URL":        strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"store":{"type":"plakar"}`, 1),
		"registry of a list":     strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"registry":["registry.example.com"]`, 1),
		"holds of a list":        strings.Replace(instanceStatusPayload, `"restart_delay":500000000}`, `"restart_delay":500000000,"holds":["/srv"]}`, 1),
		"wrong depends on peers": strings.Replace(instanceStatusPayload, `"type":"app.forking",`, `"type":"app.forking","depends_on_peers":"yes",`, 1),
		"wrong is shared":        strings.Replace(instanceStatusPayload, `"restart_delay":500000000}`, `"restart_delay":500000000,"is_shared":1}`, 1),
		"uses of a text":         strings.Replace(instanceStatusPayload, `"restart_delay":500000000}`, `"restart_delay":500000000,"uses":"prod/cfg/a"}`, 1),
		"holds of a text":        strings.Replace(instanceStatusPayload, `"restart_delay":500000000}`, `"restart_delay":500000000,"holds":{"mnt":"/srv"}}`, 1),
		"holds of a number":      strings.Replace(instanceStatusPayload, `"restart_delay":500000000}`, `"restart_delay":500000000,"holds":{"mnt":[1]}}`, 1),
		"wrong sync scope":       strings.Replace(instanceStatusPayload, `"type":"app.forking",`, `"type":"app.forking","sync_scope":1,`, 1),
		"wrong affinity":         strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"hard_affinity":"prod/svc/db"`, 1),
		"wrong provision flag":   strings.Replace(instanceStatusPayload, `"priority":50`, `"priority":50,"provision_disabled":"true"`, 1),
	}
	for name, payload := range tests {
		t.Run(name, func(t *testing.T) {
			client := &recordingJSONGetter{
				t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: payload,
			}
			if _, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"}); err == nil {
				t.Fatal("expected malformed daemon response error")
			}
			if client.calls != 1 {
				t.Errorf("got %d daemon calls, want 1", client.calls)
			}
		})
	}
}

// The status tells what froze the instance, what would refuse the start of a
// resource on the node, and the error of the configuration an undef status
// is due to, in an encapsulated status too, the error bounded as a text.
func TestGetInstanceStatusGivesBlockersConfigErrorsAndTheScopeOfAFreeze(t *testing.T) {
	longError := strings.Repeat("é", 2100)
	longReason := strings.Repeat("r", 2049)
	client := &recordingJSONGetter{
		t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{},
		payload: fmt.Sprintf(`{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{
			"config":{"csum":"test","priority":0,"scope":[]},
			"status":{"avail":"stdby up","overall":"warn","provisioned":"true","frozen_at":"2026-12-01T09:00:00Z","frozen_scope":"object",
				"resources":{
					"disk#1":{"type":"disk.drbd","label":"r0","status":"stdby up","provisioned":{"state":"true"},
						"start_blocker":{"reason":"drbd r0 disk Outdated","resync":true,"path":"prod/vol/data"}},
					"fs#1":{"type":"fs.ext4","label":"/srv","status":"undef","provisioned":{"state":"false"},"config_error":"%s"}
				},
				"encap":{"container-1":{"avail":"down","overall":"down","provisioned":"true","resources":{
					"app#1":{"type":"app.simple","label":"web","status":"down","provisioned":{"state":"true"},"start_blocker":{"reason":"%s"}}
				}}}
			}
		}}`, longError, longReason),
	}
	result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance status: %v", err)
	}
	if result.Status.FrozenScope != "object" || result.Status.FrozenAt == nil {
		t.Errorf("status = %+v, want frozen by a freeze of the object", result.Status.InstanceStatusFields)
	}
	disk, fs := result.Status.Resources["disk#1"], result.Status.Resources["fs#1"]
	if disk.StartBlocker == nil || *disk.StartBlocker != (ResourceStartBlocker{Reason: "drbd r0 disk Outdated", Resync: true, Path: "prod/vol/data"}) || disk.ConfigError != "" {
		t.Errorf("disk#1 = %+v, want blocked, a standby start of prod/vol/data lifting it", disk)
	}
	if fs.StartBlocker != nil || len([]rune(fs.ConfigError)) != 2048 || !strings.HasSuffix(fs.ConfigError, "…") {
		t.Errorf("fs#1 = %+v, want the configuration error bounded", fs)
	}
	encap := result.Status.Encap["container-1"].Resources["app#1"]
	encoded, err := json.Marshal(result.Status.Encap["container-1"])
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(encoded), "frozen_scope") || strings.Contains(string(encoded), "config_error") {
		t.Errorf("encapsulated status = %s, want neither the scope of a freeze nor a configuration error", encoded)
	}
	if encap.StartBlocker == nil || encap.StartBlocker.Reason != strings.Repeat("r", 2047)+"…" || encap.StartBlocker.Resync || result.Status.Encap["container-1"].FrozenScope != "" {
		t.Errorf("encapsulated app#1 = %+v, want blocked, the container not frozen", encap)
	}
	want := []InstanceTruncation{
		{Path: "/status/encap/container-1/resources/app#1/start_blocker/reason", Kind: "text", OriginalCount: 2049, ReturnedCount: 2048},
		{Path: "/status/resources/fs#1/config_error", Kind: "text", OriginalCount: 2100, ReturnedCount: 2048},
	}
	if !reflect.DeepEqual(result.Truncations, want) || !result.Truncated {
		t.Errorf("truncations = %+v, want %+v", result.Truncations, want)
	}
}

func TestGetInstanceStatusSortsInventoriesAndPreservesSequences(t *testing.T) {
	const firstSchedule = `{"key":"a_schedule","action":"info","schedule":"@60m","max_parallel":1,"require_collector":false,"require_provisioned":false}`
	const lastSchedule = `{"key":"z_schedule","action":"status","schedule":"@10m","max_parallel":1,"require_collector":false,"require_provisioned":false}`
	tests := []struct {
		name      string
		parents   string
		tags      string
		schedules string
	}{
		{name: "reverse", parents: `"prod/svc/z","prod/svc/a"`, tags: `"z","a","a"`, schedules: lastSchedule + "," + firstSchedule},
		{name: "sorted", parents: `"prod/svc/a","prod/svc/z"`, tags: `"a","a","z"`, schedules: firstSchedule + "," + lastSchedule},
	}
	var previous string
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &recordingJSONGetter{
				t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{},
				payload: fmt.Sprintf(`{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{
					"config":{"csum":"test","priority":0,"scope":["node-b","node-a"],"parents":[%s],"monitor_action":["restart","none"],"schedules":[%s]},
					"status":{"avail":"up","overall":"up","provisioned":"true","resources":{"app#1":{
						"type":"app.forking","label":"worker","status":"up","provisioned":{"state":"true"},"tags":[%s],
						"log":[{"level":"warn","message":"first"},{"level":"info","message":"second"}]
					}}}
				}}`, test.parents, test.schedules, test.tags),
			}
			service := New(client)
			service.now = func() time.Time { return time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC) }
			result, err := service.GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
			if err != nil {
				t.Fatalf("get sorted instance status: %v", err)
			}
			if !reflect.DeepEqual(result.Config.Parents, []string{"prod/svc/a", "prod/svc/z"}) || !reflect.DeepEqual(result.Status.Resources["app#1"].Tags, []string{"a", "a", "z"}) {
				t.Errorf("unexpected inventory order: %+v", result)
			}
			if len(result.Config.Schedules) != 2 || result.Config.Schedules[0].Key != "a_schedule" || result.Config.Schedules[1].Key != "z_schedule" {
				t.Errorf("unexpected schedule order: %+v", result.Config.Schedules)
			}
			if !reflect.DeepEqual(result.Config.Scope, []string{"node-b", "node-a"}) || !reflect.DeepEqual(result.Config.MonitorAction, []string{"restart", "none"}) || result.Status.Resources["app#1"].Log[0].Message != "first" {
				t.Errorf("changed placement, action or log sequence: %+v", result)
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			if previous != "" && previous != string(encoded) {
				t.Errorf("inventory permutation changed output")
			}
			previous = string(encoded)
		})
	}
}

func TestGetInstanceStatusBoundsMapsAndUnicodeText(t *testing.T) {
	resources := make([]string, 201)
	for n := range resources {
		resources[n] = fmt.Sprintf(`"app#%03d":{"is_disabled":false,"is_monitored":false,"is_standby":false}`, 200-n)
	}
	client := &recordingJSONGetter{
		t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{},
		payload: fmt.Sprintf(`{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{
			"config":{"csum":"test","priority":0,"scope":[],"resources":{%s},"labels":{"a/~":"%s"}}
		}}`, strings.Join(resources, ","), strings.Repeat("é", 4100)),
	}
	result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get bounded instance status: %v", err)
	}
	if len(result.Config.Resources) != 200 || !result.Truncated || len([]rune(result.Config.Labels["a/~"])) != 4096 || !strings.HasSuffix(result.Config.Labels["a/~"], "…") {
		t.Errorf("incorrect collection or Unicode text bounds: %+v", result)
	}
	if _, exists := result.Config.Resources["app#200"]; exists {
		t.Error("map truncation retained the last lexical key")
	}
	if _, exists := result.Config.Resources["app#000"]; !exists {
		t.Error("map truncation omitted the first lexical key")
	}
	want := []InstanceTruncation{
		{Path: "/config/labels/a~1~0", Kind: "text", OriginalCount: 4100, ReturnedCount: 4096},
		{Path: "/config/resources", Kind: "collection", OriginalCount: 201, ReturnedCount: 200},
	}
	if !reflect.DeepEqual(result.Truncations, want) {
		t.Errorf("truncations = %+v, want %+v", result.Truncations, want)
	}
}

func TestGetInstanceStatusBoundsStatusLogs(t *testing.T) {
	logs := make([]string, 21)
	for n := range logs {
		logs[n] = fmt.Sprintf(`{"level":"info","message":%q}`, fmt.Sprintf("message-%02d", n))
	}
	client := &recordingJSONGetter{
		t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{},
		payload: fmt.Sprintf(`{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{
			"config":{"csum":"test","priority":0,"scope":[]},
			"status":{"avail":"up","overall":"up","provisioned":"n/a","resources":{"app#1":{
				"type":"app.forking","label":"worker","status":"up","provisioned":{"state":"n/a"},"log":[%s]
			}}}
		}}`, strings.Join(logs, ",")),
	}
	result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get bounded status logs: %v", err)
	}
	got := result.Status.Resources["app#1"].Log
	if len(got) != 20 || got[0].Message != "message-00" || got[19].Message != "message-19" {
		t.Fatalf("unexpected bounded status log sequence: %+v", got)
	}
	want := []InstanceTruncation{{Path: "/status/resources/app#1/log", Kind: "collection", OriginalCount: 21, ReturnedCount: 20}}
	if !result.Truncated || !reflect.DeepEqual(result.Truncations, want) {
		t.Errorf("unexpected log truncation metadata: %+v", result.Truncations)
	}
}

func TestGetInstanceStatusBoundsEncapsulation(t *testing.T) {
	status := `{"avail":"future","overall":"future","provisioned":"n/a"}`
	for n := 0; n < 3; n++ {
		status = `{"avail":"future","overall":"future","provisioned":"n/a","encap":{"guest":` + status + `}}`
	}
	client := &recordingJSONGetter{
		t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{},
		payload: `{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{"config":{"csum":"test","priority":0,"scope":[]},"status":` + status + `}}`,
	}
	result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get bounded encapsulation: %v", err)
	}
	if !result.Truncated || len(result.Status.Encap) != 1 || len(result.Status.Encap["guest"].Encap) != 1 || len(result.Status.Encap["guest"].Encap["guest"].Encap) != 0 {
		t.Errorf("encapsulation not bounded at two levels: %+v", result.Status)
	}
	want := []InstanceTruncation{{Path: "/status/encap/guest/encap/guest/encap", Kind: "collection", OriginalCount: 1, ReturnedCount: 0}}
	if !reflect.DeepEqual(result.Truncations, want) {
		t.Errorf("truncations = %+v, want %+v", result.Truncations, want)
	}
}

func TestGetInstanceStatusRejectsJSONComplexityAndOutputBudget(t *testing.T) {
	for _, name := range []string{"depth", "nodes", "output", "truncations"} {
		t.Run(name, func(t *testing.T) {
			config := `{"csum":"test","priority":0,"scope":[]}`
			status := "null"
			wantError := "instance JSON depth or node limit exceeded"
			switch name {
			case "depth", "nodes":
				value := "false"
				if name == "depth" {
					for n := 0; n < maxInstanceStatusJSONDepth+2; n++ {
						value = `{"child":` + value + `}`
					}
				} else {
					value = `{"values":[` + strings.TrimSuffix(strings.Repeat(`[false,false],`, 100), ",") + `]}`
				}
				status = `{"avail":"up","overall":"up","provisioned":"n/a","resources":{"app#1":{"type":"app.forking","label":"worker","status":"up","provisioned":{"state":"n/a"},"info":{"value":` + value + `}}}}`
			case "output":
				labels := make([]string, 100)
				for n := range labels {
					labels[n] = fmt.Sprintf(`"label-%03d":"%s"`, n, strings.Repeat("x", 4096))
				}
				config = `{"csum":"test","priority":0,"scope":[],"labels":{` + strings.Join(labels, ",") + `}}`
				wantError = "result exceeds"
			case "truncations":
				resources := make([]string, 200)
				for n := range resources {
					resources[n] = fmt.Sprintf(`"app#%03d":{"type":"app.forking","label":"%s","status":"up","provisioned":{"state":"n/a"},"log":[{"level":"info","message":"%s"}]}`, n, strings.Repeat("x", 5000), strings.Repeat("x", 3000))
				}
				status = `{"avail":"up","overall":"up","provisioned":"n/a","resources":{` + strings.Join(resources, ",") + `}}`
				wantError = "too many instance truncations"
			}
			client := &recordingJSONGetter{
				t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{},
				payload: `{"kind":"InstanceItem","meta":{"node":"node-a","object":"prod/svc/app"},"data":{"config":` + config + `,"status":` + status + `}}`,
			}
			_, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
			if err == nil || !strings.Contains(err.Error(), wantError) {
				t.Errorf("got error %v, want %q", err, wantError)
			}
		})
	}
}

// The configuration tells the placement of the object and its timeouts:
// the affinities and the objects it uses sorted, the timeouts in
// nanoseconds, provision=false and unprovision=false; a field the daemon
// leaves out, as a daemon of before it, or a flag false, is absent.
func TestGetInstanceStatusGivesThePlacementAndTheTimeouts(t *testing.T) {
	payload := strings.Replace(instanceStatusPayload, `"unknown_private_field":"must-not-survive"`,
		`"hard_affinity":["prod/svc/db","prod/svc/cache"],"hard_anti_affinity":["prod/svc/report","prod/svc/batch"],`+
			`"soft_affinity":["prod/svc/web"],"soft_anti_affinity":["prod/svc/report","prod/svc/batch"],`+
			`"start_timeout":90000000000,"wait_syncs_timeout":3600000000000,`+
			`"provision_disabled":true,"uses":["prod/vol/data","prod/sec/web-*","prod/cfg/app"]`, 1)
	client := &recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: payload}
	result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance status: %v", err)
	}
	config := result.Config
	if !reflect.DeepEqual(config.HardAffinity, []string{"prod/svc/cache", "prod/svc/db"}) || !reflect.DeepEqual(config.HardAntiAffinity, []string{"prod/svc/batch", "prod/svc/report"}) ||
		!reflect.DeepEqual(config.SoftAffinity, []string{"prod/svc/web"}) || !reflect.DeepEqual(config.SoftAntiAffinity, []string{"prod/svc/batch", "prod/svc/report"}) {
		t.Errorf("affinities = %v %v %v %v", config.HardAffinity, config.HardAntiAffinity, config.SoftAffinity, config.SoftAntiAffinity)
	}
	if config.StartTimeout == nil || *config.StartTimeout != 90000000000 || config.WaitSyncsTimeout == nil || *config.WaitSyncsTimeout != 3600000000000 {
		t.Errorf("timeouts = %v %v", config.StartTimeout, config.WaitSyncsTimeout)
	}
	// provision=false alone: unprovision stays absent, the two not mixed.
	if config.ProvisionDisabled == nil || !*config.ProvisionDisabled || config.UnprovisionDisabled != nil {
		t.Errorf("provision flags = %v %v, want provision_disabled alone", config.ProvisionDisabled, config.UnprovisionDisabled)
	}
	unprovision := strings.Replace(instanceStatusPayload, `"unknown_private_field":"must-not-survive"`, `"unprovision_disabled":true`, 1)
	other, err := New(&recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: unprovision}).
		GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance status: %v", err)
	}
	if other.Config.UnprovisionDisabled == nil || !*other.Config.UnprovisionDisabled || other.Config.ProvisionDisabled != nil {
		t.Errorf("provision flags = %v %v, want unprovision_disabled alone", other.Config.ProvisionDisabled, other.Config.UnprovisionDisabled)
	}
	if !reflect.DeepEqual(config.Uses, []string{"prod/cfg/app", "prod/sec/web-*", "prod/vol/data"}) {
		t.Errorf("uses = %v", config.Uses)
	}

	// Left out by the daemon, they are absent from the tool too.
	result, err = New(&recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: instanceStatusPayload}).
		GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance status: %v", err)
	}
	encoded, err := json.Marshal(result.Config)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, field := range []string{"affinity", "start_timeout", "wait_syncs_timeout", "provision_disabled", `"uses"`} {
		if strings.Contains(string(encoded), field) {
			t.Errorf("config = %s, holds %s the daemon left out", encoded, field)
		}
	}
}

// Affinities and uses are bounded as the other relations of the object,
// sorted before they are bounded.
func TestGetInstanceStatusBoundsTheAffinities(t *testing.T) {
	paths := make([]string, 201)
	for n := range paths {
		paths[n] = fmt.Sprintf(`"prod/svc/s%03d"`, 200-n)
	}
	for _, field := range []string{"hard_affinity", "hard_anti_affinity", "soft_affinity", "soft_anti_affinity", "uses"} {
		t.Run(field, func(t *testing.T) {
			payload := strings.Replace(instanceStatusPayload, `"unknown_private_field":"must-not-survive"`, `"`+field+`":[`+strings.Join(paths, ",")+`]`, 1)
			client := &recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: payload}
			result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
			if err != nil {
				t.Fatalf("get instance status: %v", err)
			}
			values := map[string][]string{
				"hard_affinity": result.Config.HardAffinity, "hard_anti_affinity": result.Config.HardAntiAffinity,
				"soft_affinity": result.Config.SoftAffinity, "soft_anti_affinity": result.Config.SoftAntiAffinity, "uses": result.Config.Uses,
			}[field]
			want := []InstanceTruncation{{Path: "/config/" + field, Kind: "collection", OriginalCount: 201, ReturnedCount: 200}}
			if len(values) != 200 || values[0] != "prod/svc/s000" || values[199] != "prod/svc/s199" || !reflect.DeepEqual(result.Truncations, want) {
				t.Errorf("%d values, first %q, truncations %+v", len(values), values[0], result.Truncations)
			}
		})
	}
}

// A resource tells what it holds as configured, by class code, values
// sorted, whether it is shared and the objects it uses; its status, the block
// devices it holds while up, whether it reads the peers, and, for a kvm
// container, the scope of its files; a daemon leaving them out, they are
// absent.
func TestGetInstanceStatusGivesWhatAResourceHolds(t *testing.T) {
	payload := strings.Replace(instanceStatusPayload, `"restart_delay":500000000}`,
		`"restart_delay":500000000,"is_shared":true,"holds":{"ctr":["vm-b","vm-a"],"bdev":["/dev/sdb"]},"uses":["prod/sec/b","prod/cfg/a"]}`, 1)
	payload = strings.Replace(payload, `"type":"app.forking","label":"worker",`,
		`"type":"container.kvm","label":"worker","holds":{"bdev":["/dev/sdc","/dev/sdb"]},"depends_on_peers":true,"sync_scope":"vm-a",`, 1)
	client := &recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: payload}
	result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance status: %v", err)
	}
	configured := result.Config.Resources["app#1"]
	if configured.IsShared == nil || !*configured.IsShared ||
		!reflect.DeepEqual(configured.Holds, map[string][]string{"ctr": {"vm-a", "vm-b"}, "bdev": {"/dev/sdb"}}) ||
		!reflect.DeepEqual(configured.Uses, []string{"prod/cfg/a", "prod/sec/b"}) {
		t.Errorf("configured resource = %+v", configured)
	}
	status := result.Status.Resources["app#1"]
	if !reflect.DeepEqual(status.Holds, map[string][]string{"bdev": {"/dev/sdb", "/dev/sdc"}}) || status.DependsOnPeers == nil || !*status.DependsOnPeers || status.SyncScope != "vm-a" {
		t.Errorf("resource status = %+v", status)
	}

	result, err = New(&recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: instanceStatusPayload}).
		GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance status: %v", err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, field := range []string{"is_shared", `"holds"`, `"uses"`, "depends_on_peers", "sync_scope"} {
		if strings.Contains(string(encoded), field) {
			t.Errorf("result holds %s the daemon left out: %s", field, encoded)
		}
	}
}

// What a resource holds and uses is bounded: 20 classes, 100 values each, a
// value shortened past 1024 code points, 200 objects used, every shortening
// recorded; a scope of files longer than an identity is refused.
func TestGetInstanceStatusBoundsWhatAResourceHolds(t *testing.T) {
	var classes, values, uses []string
	for n := range 21 {
		classes = append(classes, fmt.Sprintf(`"c%02d":["v"]`, n))
	}
	for n := range 101 {
		values = append(values, fmt.Sprintf(`"/dev/d%03d"`, n))
	}
	for n := range 201 {
		uses = append(uses, fmt.Sprintf(`"prod/cfg/c%03d"`, n))
	}
	payload := strings.Replace(instanceStatusPayload, `"restart_delay":500000000}`,
		`"restart_delay":500000000,"holds":{`+strings.Join(classes, ",")+`},"uses":[`+strings.Join(uses, ",")+`]}`, 1)
	payload = strings.Replace(payload, `"type":"app.forking","label":"worker",`,
		`"type":"app.forking","label":"worker","holds":{"bdev":[`+strings.Join(values, ",")+`],"zz":["/`+strings.Repeat("x", 1100)+`"]},`, 1)
	client := &recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: payload}
	result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance status: %v", err)
	}
	want := []InstanceTruncation{
		{Path: "/config/resources/app#1/holds", Kind: "collection", OriginalCount: 21, ReturnedCount: 20},
		{Path: "/config/resources/app#1/uses", Kind: "collection", OriginalCount: 201, ReturnedCount: 200},
		{Path: "/status/resources/app#1/holds/bdev", Kind: "collection", OriginalCount: 101, ReturnedCount: 100},
		{Path: "/status/resources/app#1/holds/zz/0", Kind: "text", OriginalCount: 1101, ReturnedCount: 1024},
	}
	if len(result.Config.Resources["app#1"].Holds) != 20 || len(result.Config.Resources["app#1"].Uses) != 200 ||
		len(result.Status.Resources["app#1"].Holds["bdev"]) != 100 || !reflect.DeepEqual(result.Truncations, want) {
		t.Errorf("truncations = %+v", result.Truncations)
	}

	long := strings.Replace(instanceStatusPayload, `"type":"app.forking",`, `"type":"app.forking","sync_scope":"`+strings.Repeat("v", 513)+`",`, 1)
	if _, err := New(&recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: long}).
		GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"}); err == nil {
		t.Error("a scope of files of 513 code points was not refused")
	}
}

// A switch failed before it stopped its source points to the blockers of
// the destination, and a failure whose reason the monitor keeps names it.
func TestGetInstanceStatusTellsWhereTheCauseOfAFailureIs(t *testing.T) {
	for _, test := range []struct {
		state, reason, want, notWant string
	}{
		{state: "wait destination failed", want: "list_object_resources", notWant: "state_reason"},
		{state: "wait destination failed", reason: "dest node-b disk#1: drbd r0 disk Diskless", want: "list_object_resources with this path gives the start_blocker of the resources on each node; monitor.state_reason"},
		{state: "wait affinity failed", reason: "hard affinity with prod/svc/db: not up, and not coming up", want: "has its reason in monitor.state_reason", notWant: "keeps no error message"},
		{state: "start failed", want: "get_instance_logs", notWant: "state_reason"},
	} {
		monitor := `"state":"` + test.state + `"`
		if test.reason != "" {
			monitor += `,"state_reason":"` + test.reason + `"`
		}
		payload := strings.Replace(instanceStatusPayload, `"state":"future-state"`, monitor, 1)
		client := &recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: payload}
		result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
		if err != nil {
			t.Fatalf("%s: %v", test.state, err)
		}
		if result.Monitor.StateReason != test.reason {
			t.Errorf("state %q: reason %q, want %q", test.state, result.Monitor.StateReason, test.reason)
		}
		if !strings.Contains(result.FailureNote, test.want) || (test.notWant != "" && strings.Contains(result.FailureNote, test.notWant)) {
			t.Errorf("state %q, reason %q: note %q, want %q in it and not %q", test.state, test.reason, result.FailureNote, test.want, test.notWant)
		}
		if strings.Contains(test.state, "destination") != strings.Contains(result.FailureNote, "still runs") {
			t.Errorf("state %q: note %q", test.state, result.FailureNote)
		}
	}
}

// The reason of a failure state is bounded as get_object_status bounds it,
// the shortening recorded.
func TestGetInstanceStatusBoundsTheStateReason(t *testing.T) {
	payload := strings.Replace(instanceStatusPayload, `"state":"future-state"`, `"state":"wait affinity failed","state_reason":"`+strings.Repeat("r", 501)+`"`, 1)
	client := &recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: payload}
	result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
	if err != nil {
		t.Fatalf("get instance status: %v", err)
	}
	want := []InstanceTruncation{{Path: "/monitor/state_reason", Kind: "text", OriginalCount: 501, ReturnedCount: 500}}
	if result.Monitor.StateReason != strings.Repeat("r", 499)+"…" || !reflect.DeepEqual(result.Truncations, want) {
		t.Errorf("reason of %d code points, truncations %+v", len([]rune(result.Monitor.StateReason)), result.Truncations)
	}
}

// A monitor state of failure points to the logs of the instance, where its
// cause is; another state carries no note.
func TestGetInstanceStatusPointsAFailedStateToTheLogs(t *testing.T) {
	for _, test := range []struct {
		state string
		note  bool
	}{{"start failed", true}, {"provision failed", true}, {"future-state", false}, {"idle", false}} {
		payload := strings.Replace(instanceStatusPayload, `"future-state"`, `"`+test.state+`"`, 1)
		client := &recordingJSONGetter{t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: payload}
		result, err := New(client).GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
		if err != nil {
			t.Fatalf("%s: %v", test.state, err)
		}
		if (result.FailureNote != "") != test.note || (test.note && !strings.Contains(result.FailureNote, "get_instance_logs")) {
			t.Errorf("state %q: got note %q, want one %v", test.state, result.FailureNote, test.note)
		}
	}
}

// The blocks below are what om3 v3.0.3 writes, encoded by its own types.
const (
	daemonScheduleConfigJSON = `{"action":"run","schedule":"","key":"task#1.schedule","max_parallel":0,"require_collector":false,"require_provisioned":false,"on":["NetworkPeersUpdated,name=backend1"],"pace":"@30s","one_instance":true}`
	daemonConfigJSON         = `{"csum":"c1","priority":0,"scope":["n1"],"updated_at":"2026-12-24T10:00:00Z","schedules":[` + daemonScheduleConfigJSON + `],"drpnodes":["n9","n8"],"orchestrate":"","placement_policy":"","resource":null,"stonith":false,"subset":null,"is_disabled":false}`
	daemonMonitorJSON        = `{"global_expect":"init","global_expect_updated_at":"0001-01-01T00:00:00Z","global_expect_options":null,"is_leader":false,"is_ha_leader":false,"local_expect":"init","local_expect_updated_at":"0001-01-01T00:00:00Z","orchestration_id":"00000000-0000-0000-0000-000000000000","orchestration_is_done":false,"session_id":"00000000-0000-0000-0000-000000000000","state":"idle","state_updated_at":"2026-12-24T10:00:00Z","issues":["purged at T, this version of the config deleted"],"monitor_action_executed_at":"0001-01-01T00:00:00Z","preserved":false,"updated_at":"2026-12-24T10:00:00Z"}`
	daemonResourceJSON       = `{"label":"l","status":"warn","type":"sync.rsync","provisioned":{"mtime":"0001-01-01T00:00:00Z","state":"undef"},"stopped":true,"rpo_breached_at":"2026-12-24T10:00:00Z"}`
	daemonStatusJSON         = `{"avail":"up","frozen_at":"0001-01-01T00:00:00Z","last_started_at":"0001-01-01T00:00:00Z","overall":"undef","provisioned":"undef","resource":{"sync#1":` + daemonResourceJSON + `},"status_group":{"ip":"up","sync":"warn"},"stopped_at":"2026-12-24T10:00:00Z","updated_at":"2026-12-24T10:00:00Z","config_csum":"c0","usage":{"used":512,"size":1024,"measured_at":"2026-12-24T10:00:00Z"},"rpo_breached_at":"2026-12-24T10:00:00Z"}`
	daemonAtJSON             = "2026-12-24T10:00:00Z"
)

func TestGetInstanceStatusGivesTheFieldsOfRecentDaemons(t *testing.T) {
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
	config := strings.NewReplacer(`"resource":null,`, "", `"subset":null,`, "").Replace(daemonConfigJSON)
	result := read(config, daemonMonitorJSON, daemonStatusJSON)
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
	if status.StatusGroup["ip"] != "up" || status.StatusGroup["sync"] != "warn" || status.ConfigCsum != "c0" || status.RPOBreachedAt == nil || *status.RPOBreachedAt != daemonAtJSON {
		t.Errorf("status %+v", status)
	}
	if status.Usage == nil || status.Usage.Used != 512 || status.Usage.Size != 1024 || *status.Usage.MeasuredAt != daemonAtJSON {
		t.Errorf("usage %+v", status.Usage)
	}
	if rpo := status.Resources["sync#1"].RPOBreachedAt; rpo == nil || *rpo != daemonAtJSON {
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
