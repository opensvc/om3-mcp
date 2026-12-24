package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

type fakeJSONGetter struct {
	t       *testing.T
	payload string
}

func (f *fakeJSONGetter) GetJSON(_ context.Context, path string, query url.Values, output any) error {
	recordRoute("GET", path)
	f.t.Helper()
	if path != "/api/cluster/status" {
		f.t.Errorf("got path %q, want /api/cluster/status", path)
	}
	if len(query) != 0 {
		f.t.Errorf("got unexpected cluster status query %v, want no parameters", query)
	}
	return json.Unmarshal([]byte(f.payload), output)
}

func TestGetNodeStatusReportsTheDaemonSubsystems(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: `{
		"cluster": {
			"config": {
				"id": "cluster-123", "name": "prod", "nodes": ["node-a", "node-b"],
				"quorum": true, "listener": {"addr": "::", "port": 1215}
			},
			"node": {
				"node-a": {
					"config": {"env":"PRD","labels":{"zone":"z1","rack":"r2"},"maintenance_grace_period":60000000000,"rejoin_grace_period":90000000000,"ready_period":5000000000,"min_avail_mem_pct":2},
					"status": {
						"agent": "v3.0.0", "api": 1, "compat": 2,
						"is_leader": true, "is_overloaded": false,
						"booted_at": "2026-07-10T17:23:14+09:00"
					},
					"daemon": {
						"pid": 2610, "started_at": "2026-07-10T17:23:35+09:00",
						"daemondata": {"id":"daemondata","state":"future-state","configured_at":"2026-07-10T17:23:30Z","created_at":"2026-07-10T17:23:31Z","updated_at":"2026-07-10T17:23:32Z","queue_size":3},
						"listener": {"id":"listener","state":"running","configured_at":"c1","created_at":"c2","updated_at":"c3","addr":"::","port":"1215","rate_limiter":{"rate":20,"burst":100,"expires":60000000000}},
						"dns": {"id":"dns","state":"running","configured_at":"d1","created_at":"d2","updated_at":"d3","nameservers":["192.0.2.53","2001:db8::53"],
							"refreshed_at":"2026-07-10T17:23:40+09:00","completed_at":"2026-07-10T17:24:05+09:00","primary":"127.0.0.1:953"},
						"collector": {"id":"collector","state":"disabled","configured_at":"o1","created_at":"o2","updated_at":"o3","url":"https://alice:secret@collector.example:8443/private/token?jwt=hidden#fragment"},
						"scheduler": {"id":"scheduler","state":"running","configured_at":"s1","created_at":"s2","updated_at":"s3","count":2,"max_running":10},
						"runner_imon": {"id":"runner_imon","state":"running","configured_at":"r1","created_at":"r2","updated_at":"r3","max_running":12}
					}
				}
			}
		},
		"daemon": {"nodename": "node-b", "routines": 121}
	}`})

	// The receiving daemon is node-b: the node asked for is reported, not it.
	result, err := service.GetNodeStatus(context.Background(), "node-a")
	if err != nil {
		t.Fatalf("get node status: %v", err)
	}
	if result.Config == nil || result.Config.Env != "PRD" || len(result.Config.Labels) != 2 || result.Config.Labels["zone"] != "z1" ||
		result.Config.MaintenanceGracePeriodNS != 60000000000 || result.Config.RejoinGracePeriodNS != 90000000000 ||
		result.Config.ReadyPeriodNS != 5000000000 || result.Config.LabelsTruncated {
		t.Errorf("got config %#v, want the published node configuration facts", result.Config)
	}
	if result.Provenance.ServedBy != "node-b" {
		t.Errorf("got served_by %q, want the answering daemon node-b", result.Provenance.ServedBy)
	}
	status := result.Daemon
	if result.Node != "node-a" || status.PID != 2610 || status.StartedAt != "2026-07-10T17:23:35+09:00" {
		t.Errorf("got daemon %#v, want the process facts of node-a", status)
	}
	if result.Status.AgentVersion != "v3.0.0" {
		t.Errorf("got agent version %q, want v3.0.0", result.Status.AgentVersion)
	}
	// The id of a subsystem repeats its key and is left out: the fixtures
	// hold it, the result does not.
	if encoded, _ := json.Marshal(status.Subsystems); strings.Contains(string(encoded), `"id"`) {
		t.Errorf("a subsystem id is returned: %s", encoded)
	}
	if status.Subsystems.DaemonData == nil || status.Subsystems.DaemonData.State != "future-state" || status.Subsystems.DaemonData.QueueSize != 3 {
		t.Errorf("got daemondata %#v, want exact unknown state and queue size", status.Subsystems.DaemonData)
	}
	if status.Subsystems.Listener == nil || status.Subsystems.Listener.RateLimiter.ExpiresNS != 60000000000 {
		t.Errorf("got listener %#v, want exact runtime listener facts", status.Subsystems.Listener)
	}
	if dns := status.Subsystems.DNS; dns == nil || dns.NameserversTotal != 2 || dns.NameserversTruncated ||
		dns.CompletedAt == nil || *dns.CompletedAt != "2026-07-10T17:24:05+09:00" || dns.Primary == nil || *dns.Primary != "127.0.0.1:953" || dns.PrimaryError != "" {
		t.Errorf("got DNS %#v, want two untruncated nameservers and the zones served", status.Subsystems.DNS)
	}
	endpoint := status.Subsystems.Collector.Endpoint
	if !endpoint.Valid || endpoint.Scheme != "https" || endpoint.Host != "collector.example:8443" || !endpoint.UserInfoRedacted || !endpoint.PathRedacted || !endpoint.QueryRedacted || !endpoint.FragmentRedacted {
		t.Errorf("got collector endpoint %#v, want credential-safe projection", endpoint)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal node status: %v", err)
	}
	for _, secret := range []string{"alice", "secret", "private/token", "jwt=hidden", "#fragment"} {
		if strings.Contains(string(encoded), secret) {
			t.Errorf("node status leaks collector URL component %q: %s", secret, encoded)
		}
	}
}

func TestDaemonSubsystemsPreserveMissingDataAndBoundNameservers(t *testing.T) {
	nameservers := make([]string, maxDaemonDNSNameservers+1)
	for i := range nameservers {
		nameservers[i] = "192.0.2.53"
	}
	result := daemonSubsystems(clusterNodeDaemon{DNS: &daemonDNSStatus{Nameservers: nameservers}})
	if result.DaemonData != nil || result.Listener != nil || result.Collector != nil || result.Scheduler != nil || result.RunnerIMon != nil {
		t.Errorf("absent subsystems must remain null: %#v", result)
	}
	if result.DNS == nil || result.DNS.NameserversTotal != maxDaemonDNSNameservers+1 || len(result.DNS.Nameservers) != maxDaemonDNSNameservers || !result.DNS.NameserversTruncated {
		t.Errorf("got unbounded DNS nameservers: %#v", result.DNS)
	}
}

// The DNS subsystem gives how far the daemon is in serving the zones: the
// times it was refreshed and complete, the zero time of not yet given empty,
// the address it bound and its bind error, bounded. A daemon of before
// v3.0.0-rc76 gives none of them, and one of v3.0.0-rc76 on republishes a
// node of before it with the times zero and no address, given empty.
func TestDaemonSubsystemsTellHowFarTheZonesAreServed(t *testing.T) {
	const zero = "0001-01-01T00:00:00Z"
	unprivileged := "the port 5353 is not privileged, net.ipv4.ip_unprivileged_port_start being 1024: any user of the node may bind it while the daemon is down"
	long := strings.Repeat("e", 600)
	for _, test := range []struct {
		name, raw string
		want      map[string]any
	}{
		{name: "served", raw: `"refreshed_at":"2026-12-04T09:57:00+01:00","completed_at":"2026-12-04T09:57:29+01:00","primary":"127.0.0.1:5353","primary_error":"` + unprivileged + `"`,
			want: map[string]any{"refreshed_at": "2026-12-04T09:57:00+01:00", "completed_at": "2026-12-04T09:57:29+01:00", "primary": "127.0.0.1:5353", "primary_error": unprivileged}},
		{name: "bound, not complete", raw: `"refreshed_at":"2026-12-04T09:57:00+01:00","completed_at":"` + zero + `","primary":"127.0.0.1:953"`,
			want: map[string]any{"refreshed_at": "2026-12-04T09:57:00+01:00", "completed_at": "", "primary": "127.0.0.1:953", "primary_error": nil}},
		{name: "not bound", raw: `"refreshed_at":"` + zero + `","completed_at":"` + zero + `","primary":"","primary_error":"listen udp 127.0.0.1:953: bind: address already in use"`,
			want: map[string]any{"refreshed_at": "", "completed_at": "", "primary": "", "primary_error": "listen udp 127.0.0.1:953: bind: address already in use"}},
		{name: "no nameserver served", raw: `"refreshed_at":"2026-12-04T09:57:00+01:00","completed_at":"2026-12-04T09:57:29+01:00","primary":""`,
			want: map[string]any{"refreshed_at": "2026-12-04T09:57:00+01:00", "completed_at": "2026-12-04T09:57:29+01:00", "primary": "", "primary_error": nil}},
		{name: "older node through a newer daemon", raw: `"refreshed_at":"` + zero + `","completed_at":"` + zero + `","primary":""`,
			want: map[string]any{"refreshed_at": "", "completed_at": "", "primary": "", "primary_error": nil}},
		{name: "older daemon", raw: `"nameservers":["192.0.2.53"]`,
			want: map[string]any{"refreshed_at": nil, "completed_at": nil, "primary": nil, "primary_error": nil}},
		{name: "null times", raw: `"refreshed_at":null,"completed_at":null,"primary":null`,
			want: map[string]any{"refreshed_at": nil, "completed_at": nil, "primary": nil, "primary_error": nil}},
		{name: "long error", raw: `"primary":"","primary_error":"` + long + `"`,
			want: map[string]any{"refreshed_at": nil, "completed_at": nil, "primary": "", "primary_error": strings.Repeat("e", 511) + "…"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var dns daemonDNSStatus
			if err := json.Unmarshal([]byte(`{"state":"running",`+test.raw+`}`), &dns); err != nil {
				t.Fatalf("decode: %v", err)
			}
			encoded, err := json.Marshal(daemonSubsystems(clusterNodeDaemon{DNS: &dns}).DNS)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var got map[string]any
			if err := json.Unmarshal(encoded, &got); err != nil {
				t.Fatalf("decode the result: %v", err)
			}
			for field, want := range test.want {
				value, present := got[field]
				if want == nil && present || want != nil && value != want {
					t.Errorf("%s = %v (present %v), want %v: %s", field, value, present, want, encoded)
				}
			}
		})
	}
}

func TestDaemonCollectorEndpointRejectsMalformedAndBoundsComponents(t *testing.T) {
	malformed := daemonCollectorEndpoint("://secret")
	if !malformed.Configured || malformed.Valid || malformed.Host != "" {
		t.Errorf("got malformed endpoint %#v", malformed)
	}
	bounded := daemonCollectorEndpoint("https://" + strings.Repeat("a", maxDaemonEndpointComponentRunes+1) + ".example")
	if !bounded.Valid || !bounded.ComponentsTruncated || len([]rune(bounded.Host)) != maxDaemonEndpointComponentRunes {
		t.Errorf("got unbounded endpoint %#v", bounded)
	}
}

func TestServedByIsOmittedWithoutAValidDaemonNodeName(t *testing.T) {
	for _, payload := range []string{
		`{"cluster":{"config":{"nodes":["node-a"]},"node":{"node-a":{"status":{"agent":"v3"}}}}}`,
		`{"cluster":{"config":{"nodes":["node-a"]},"node":{"node-a":{"status":{"agent":"v3"}}}},"daemon":{"nodename":"node a"}}`,
	} {
		result, err := New(&fakeJSONGetter{t: t, payload: payload}).GetNodeStatus(context.Background(), "node-a")
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(result.Provenance)
		if result.Provenance.ServedBy != "" || strings.Contains(string(encoded), "served_by") {
			t.Fatalf("payload %s gave provenance %s", payload, encoded)
		}
	}
}

func TestNodeConfigFactsBoundLabels(t *testing.T) {
	labels := map[string]string{"long": strings.Repeat("v", maxNodeLabelValueRunes+1)}
	for i := 0; i < maxNodeLabels; i++ {
		labels[fmt.Sprintf("l%03d", i)] = "x"
	}
	facts := nodeConfigFacts(clusterNodeConfig{Labels: labels})
	if len(facts.Labels) != maxNodeLabels || !facts.LabelsTruncated || facts.Labels == nil {
		t.Fatalf("got %d labels, truncated %v", len(facts.Labels), facts.LabelsTruncated)
	}
	if empty := nodeConfigFacts(clusterNodeConfig{}); empty.Labels == nil || len(empty.Labels) != 0 {
		t.Fatalf("an absent label map must be an empty object: %#v", empty)
	}
}

func TestGetNodeStatusGivesTheCollectorUnreachable(t *testing.T) {
	for payload, want := range map[string]string{
		`,"speaker":"n1","unreachable_since":"2026-12-24T10:00:00Z"`: "n1 2026-12-24T10:00:00Z",
		`,"speaker":"n2"`: "n2 ",
		``:                " ",
	} {
		client := &fakeJSONGetter{t: t, payload: `{"cluster":{"config":{"nodes":["n1"]},"node":{"n1":{"daemon":{"collector":{"url":"https://c/"` + payload + `}}}}}}`}
		status, err := New(client).GetNodeStatus(context.Background(), "n1")
		if err != nil {
			t.Fatal(err)
		}
		collector := status.Daemon.Subsystems.Collector
		if got := collector.Speaker + " " + collector.UnreachableSince; got != want {
			t.Errorf("collector %q, want %q", got, want)
		}
	}
}
