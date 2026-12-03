package core

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestGetNodeStatusFiltersClusterView(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: `{
		"cluster": {
			"config": {"nodes": ["node-b", "node-a", "node-a"]},
			"node": {
				"node-a": {"status": {"agent": "other-node"}},
				"node-b": {
					"config": {"min_avail_mem_pct": 5, "min_avail_swap_pct": 0, "sshkey": "private-key-must-not-leak"},
					"stats": {"load_15m": 0.4, "mem_avail": 82, "mem_total": 4096, "score": 67, "swap_avail": 0, "swap_total": 0},
					"status": {"agent": "v3.0.0", "api": 1, "compat": 2, "is_leader": true,
						"is_overloaded": false, "booted_at": "2026-09-18T09:00:00Z", "frozen_at": "0001-01-01T00:00:00Z"},
					"monitor": {"state": "idle", "global_expect": "none", "local_expect": "none",
						"orchestration_id": "", "orchestration_is_done": true, "updated_at": "2026-09-18T10:00:00Z"},
					"daemon": {"heartbeat": {
						"updated_at": "2026-09-18T09:00:00Z",
						"last_message": {"from":"node-a","patch_length":3,"type":"patch"},
						"last_messages": [{"from":"node-a","patch_length":4,"type":"full"}],
						"secret_version": {"main":5,"alt":4},
						"streams": [
							{"id":"hb#2.tx","type":"unicast","state":"unexpected-state","configured_at":"c2","created_at":"r2","updated_at":"u2",
							 "alerts":[{"severity":"warning","message":"raw alert"}],"peers":{"node-a":{"desc":"to node-a","is_beating":false,"changed_at":"x","last_beating_at":"y"}}},
							{"id":"hb#1.rx","type":"unicast","state":"running","configured_at":"c1","created_at":"r1","updated_at":"0001-01-01T00:00:00Z","peers":{}}
						]
					}}
				}
			}
		}
	}`})
	service.now = func() time.Time { return time.Date(2026, 9, 18, 10, 0, 30, 0, time.UTC) }

	status, err := service.GetNodeStatus(context.Background(), "node-b")
	if err != nil {
		t.Fatalf("get node status: %v", err)
	}
	if status.Node != "node-b" || status.Status.AgentVersion != "v3.0.0" || !status.Status.IsLeader {
		t.Errorf("unexpected selected node status %+v", status)
	}
	if status.Monitor.State != "idle" || status.Monitor.UpdatedAt != "2026-09-18T10:00:00Z" {
		t.Errorf("unexpected node monitor %+v", status.Monitor)
	}
	if status.Stats == nil || status.Stats.MemAvailPct != 82 || status.Stats.SwapTotalMB != 0 {
		t.Errorf("unexpected node stats %+v", status.Stats)
	}
	if status.Policy == nil || status.Policy.MinAvailMemPct != 5 || status.Policy.MinAvailSwapPct != 0 {
		t.Errorf("unexpected node policy %+v", status.Policy)
	}
	if !status.Membership.IsConfigured || status.Membership.ConfiguredPeers.Total != 1 || status.Membership.ConfiguredPeers.Items[0] != "node-a" {
		t.Errorf("unexpected node membership %+v", status.Membership)
	}
	if status.Heartbeat == nil || status.Heartbeat.UpdatedAt != "2026-09-18T09:00:00Z" || status.Heartbeat.Streams.Count != 2 {
		t.Errorf("unexpected node heartbeat %+v", status.Heartbeat)
	} else {
		first := status.Heartbeat.Streams.Items[0]
		second := status.Heartbeat.Streams.Items[1]
		if first.ID != "hb#1.rx" || first.UpdatedAt != "0001-01-01T00:00:00Z" || second.State != "unexpected-state" || second.Peers.Items[0].IsBeating || second.Alerts.Items[0].Message != "raw alert" {
			t.Errorf("heartbeat facts were changed: %+v", status.Heartbeat)
		}
	}
	if status.Provenance.Source != provenanceSourceOpenSVCDaemon || status.Provenance.ObservedAt != "2026-09-18T10:00:30Z" {
		t.Errorf("unexpected provenance %+v", status.Provenance)
	}
	encoded, err := json.Marshal(status)
	if err != nil {
		t.Fatalf("marshal node status: %v", err)
	}
	if strings.Contains(string(encoded), "private-key-must-not-leak") || strings.Contains(string(encoded), "other-node") {
		t.Errorf("result includes unrelated or private node data: %s", encoded)
	}
	if strings.Contains(string(encoded), `"frozen_scope"`) {
		t.Errorf("a node not frozen tells the scope of a freeze: %s", encoded)
	}
	for _, forbidden := range []string{`"healthy"`, `"degraded"`, `"heartbeat_status_stale"`, `"heartbeat_peer_not_beating"`} {
		if strings.Contains(string(encoded), forbidden) {
			t.Errorf("factual result contains deterministic diagnosis %q: %s", forbidden, encoded)
		}
	}
}

func TestGetNodeStatusKeepsMissingHeartbeatNull(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: `{
		"cluster": {
			"config": {"nodes": ["node-a"]},
			"node": {"node-a": {"status": {"agent": "v3.0.0"}}}
		}
	}`})
	status, err := service.GetNodeStatus(context.Background(), "node-a")
	if err != nil {
		t.Fatalf("get node status: %v", err)
	}
	if status.Heartbeat != nil {
		t.Errorf("heartbeat = %+v, want null", status.Heartbeat)
	}
	if !status.Membership.IsConfigured || status.Membership.ConfiguredPeers.Total != 0 || status.Membership.ConfiguredPeers.Items == nil {
		t.Errorf("membership = %+v", status.Membership)
	}
}

func TestNodeMembershipFactsAreDistinctSortedAndBounded(t *testing.T) {
	nodes := make([]string, 0, maxNodeStatusConfiguredPeers+3)
	nodes = append(nodes, "selected", "peer-999", "peer-999")
	for i := 0; i <= maxNodeStatusConfiguredPeers; i++ {
		nodes = append(nodes, fmt.Sprintf("peer-%03d", i))
	}
	result := nodeMembershipFacts("selected", nodes)
	if !result.IsConfigured || result.ConfiguredPeers.Total != maxNodeStatusConfiguredPeers+2 || result.ConfiguredPeers.Count != maxNodeStatusConfiguredPeers || !result.ConfiguredPeers.Truncated {
		t.Fatalf("membership = %+v", result)
	}
	if result.ConfiguredPeers.Items[0] != "peer-000" || result.ConfiguredPeers.Items[len(result.ConfiguredPeers.Items)-1] != "peer-199" {
		t.Errorf("configured peers are not sorted and bounded: first=%q last=%q", result.ConfiguredPeers.Items[0], result.ConfiguredPeers.Items[len(result.ConfiguredPeers.Items)-1])
	}
}

func TestGetNodeStatusRejectsUnknownAndMissingNodes(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: `{"cluster":{"config":{"nodes":["node-a"]},"node":{}}}`})
	for _, test := range []struct {
		name string
		want string
	}{
		{name: "", want: "one exact"},
		{name: "_", want: "one exact"},
		{name: "node-*", want: "one exact"},
		{name: "node-a ", want: "one exact"},
		{name: "node-a", want: "no published status data"},
		{name: "node-b", want: "not present"},
	} {
		_, err := service.GetNodeStatus(context.Background(), test.name)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("node %q: got error %v, want %q", test.name, err, test.want)
		}
	}
}

// nodeInstancesPayload holds node-a with its instances: test/svc/ha, whose
// other nodes are node-b, frozen and holding it up, node-c, holding it start
// failed, not provisioned and stopped on purpose, and node-d, which publishes
// no status; test/svc/alone, of a scope of node-a only, stopped on purpose;
// test/svc/flex, whose object record lacks the scope and the topology, which
// the instance configuration gives; foo, a service of the root namespace, and
// test/vol/data, a volume. A secret, a user, a cfg, a namespace configuration
// and the cluster, which run nothing, are left out, and so is the instance of
// node-b node-a does not hold.
const nodeInstancesPayload = `{
	"cluster": {
		"config": {"nodes": ["node-a", "node-b", "node-c", "node-d"]},
		"node": {
			"node-a": {
				"status": {"agent": "v3.0.0", "frozen_at": "0001-01-01T00:00:00Z"},
				"monitor": {"state": "idle"},
				"instance": {
					"test/svc/ha": {
						"status": {"avail": "stdby up", "overall": "stdby up", "provisioned": "true", "frozen_at": "0001-01-01T00:00:00Z", "stopped_at": "0001-01-01T00:00:00Z"},
						"monitor": {"state": "idle", "global_expect": "placed", "local_expect": "started"},
						"config": {"scope": ["node-a", "node-b", "node-c", "node-d"], "orchestrate": "no", "topology": "flex"}
					},
					"test/svc/alone": {
						"status": {"avail": "down", "overall": "down", "provisioned": "true", "stopped_at": "2026-11-25T12:50:20Z", "frozen_at": "2026-11-25T12:50:00Z", "frozen_scope": "instance"},
						"monitor": {"state": "idle", "global_expect": "none", "local_expect": "none"},
						"config": {"scope": ["node-a"], "orchestrate": "ha", "topology": "failover"}
					},
					"test/svc/deleted": {"config": null, "monitor": null, "status": null},
					"test/svc/flex": {
						"status": {"avail": "up", "overall": "up", "provisioned": "true"},
						"monitor": {"state": "idle"},
						"config": {"scope": ["node-a", "node-b"], "orchestrate": "start", "topology": "flex"}
					},
					"foo": {"status": {"avail": "up", "overall": "up"}, "config": {"scope": ["node-a"]}},
					"test/vol/data": {"status": {"avail": "up", "overall": "up"}, "config": {"scope": ["node-a"]}},
					"test/sec/keys": {"status": {"avail": "n/a", "overall": "n/a"}},
					"test/usr/alice": {"status": {"avail": "n/a", "overall": "n/a"}},
					"test/cfg/settings": {"status": {"avail": "n/a", "overall": "n/a"}},
					"test/": {"status": {"avail": "n/a", "overall": "n/a"}},
					"/": {"status": {"avail": "n/a", "overall": "n/a"}},
					"cluster": {"status": {"avail": "n/a", "overall": "n/a"}}
				}
			},
			"node-b": {
				"status": {"agent": "v3.0.0", "frozen_at": "2026-12-01T09:00:00Z", "frozen_scope": "cluster"},
				"monitor": {"state": "idle"},
				"instance": {
					"test/svc/ha": {"status": {"avail": "up", "overall": "up", "provisioned": "true", "frozen_at": "0001-01-01T00:00:00Z"}, "monitor": {"state": "idle"}},
					"test/svc/other": {"status": {"avail": "up", "overall": "up"}}
				}
			},
			"node-c": {
				"status": {"agent": "v3.0.0"},
				"monitor": {"state": "idle"},
				"instance": {
					"test/svc/ha": {"status": {"avail": "down", "overall": "down", "provisioned": "false", "stopped_at": "2026-11-30T08:00:00Z", "frozen_at": "2026-11-30T07:00:00Z", "frozen_scope": "object",
						"resources": {"ip#1": {"status": "down"}, "disk#2": {"status": "stdby up", "start_blocker": {"reason": "drbd r1 disk Diskless", "path": "test/vol/data"}}, "disk#1": {"status": "stdby up", "start_blocker": {"reason": "drbd r0 disk Outdated", "resync": true}}}},
						"monitor": {"state": "start failed"}}
				}
			}
		},
		"object": {
			"test/svc/ha": {"avail": "up", "orchestrate": "ha", "topology": "failover", "scope": ["node-a", "node-b", "node-c", "node-d"]},
			"test/svc/alone": {"avail": "down", "orchestrate": "ha", "topology": "failover", "scope": ["node-a"]},
			"test/svc/flex": {"avail": "up", "orchestrate": "start"}
		}
	}
}`

// A frozen node tells what froze it: here a freeze of the cluster.
func TestGetNodeStatusGivesTheScopeOfItsFreeze(t *testing.T) {
	status, err := New(&fakeJSONGetter{t: t, payload: nodeInstancesPayload}).GetNodeStatus(context.Background(), "node-b")
	if err != nil {
		t.Fatalf("get node status: %v", err)
	}
	if status.Status.FrozenAt != "2026-12-01T09:00:00Z" || status.Status.FrozenScope != "cluster" {
		t.Errorf("status = %+v, want frozen by a freeze of the cluster", status.Status)
	}
}

func TestGetNodeStatusLeavesInstancesOut(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: nodeInstancesPayload})
	status, err := service.GetNodeStatus(context.Background(), "node-a")
	if err != nil {
		t.Fatalf("get node status: %v", err)
	}
	if status.Instances != nil {
		t.Errorf("instances = %+v, want none unless asked", status.Instances)
	}
	encoded, err := json.Marshal(status)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(encoded), `"instances"`) {
		t.Errorf("the output holds instances unasked: %s", encoded)
	}
}

func TestReadNodeStatusGivesItsInstancesAndTheirPeers(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: nodeInstancesPayload})
	status, err := service.ReadNodeStatus(context.Background(), "node-a", true)
	if err != nil {
		t.Fatalf("read node status: %v", err)
	}
	list := status.Instances
	if list == nil || list.Total != 5 || list.Count != 5 || list.Truncated || list.PeersTruncated || list.StartBlockersTruncated {
		t.Fatalf("instances = %+v", list)
	}
	items := map[string]NodeHeldInstance{}
	var paths []string
	for _, item := range list.Items {
		items[item.Path] = item
		paths = append(paths, item.Path)
	}
	if strings.Join(paths, " ") != "foo test/svc/alone test/svc/flex test/svc/ha test/vol/data" {
		t.Errorf("paths = %v, want the svc and vol sorted, every other kind, the instance of a deleted object, all null, and node-b's own left out", paths)
	}
	if items["foo"].Kind != "svc" || items["test/vol/data"].Kind != "vol" || items["test/svc/ha"].Kind != "svc" {
		t.Errorf("kinds: foo %q, data %q, ha %q", items["foo"].Kind, items["test/vol/data"].Kind, items["test/svc/ha"].Kind)
	}

	alone := items["test/svc/alone"]
	if alone.Availability != "down" || alone.StoppedAt != "2026-11-25T12:50:20Z" || alone.FrozenAt != "2026-11-25T12:50:00Z" || alone.FrozenScope != "instance" ||
		alone.Orchestrate != "ha" || alone.ScopeTotal != 1 || len(alone.Peers) != 0 || alone.PeersTruncated {
		t.Errorf("alone = %+v, want stopped on purpose, no other node", alone)
	}

	// The object record wins over the instance configuration, field by field.
	flex := items["test/svc/flex"]
	if flex.Orchestrate != "start" || flex.Topology != "flex" || flex.ScopeTotal != 2 || len(flex.Peers) != 1 || flex.Peers[0].Node != "node-b" {
		t.Errorf("flex = %+v, want the topology and the scope the record lacks taken from the instance configuration", flex)
	}

	ha := items["test/svc/ha"]
	if ha.Orchestrate != "ha" || ha.Topology != "failover" || ha.ScopeTotal != 4 {
		t.Errorf("ha = %+v, want the object record before the instance configuration", ha)
	}
	if ha.Availability != "stdby up" || ha.FrozenAt != "" || ha.FrozenScope != "" || ha.StoppedAt != "" || ha.MonitorState != "idle" ||
		ha.GlobalExpect != "placed" || ha.LocalExpect != "started" || len(ha.Peers) != 3 {
		t.Fatalf("ha = %+v, want the zero times empty and the targets kept", ha)
	}
	want := []NodeHeldInstancePeer{
		{Node: "node-b", Reported: true, NodeFrozenAt: "2026-12-01T09:00:00Z", NodeFrozenScope: "cluster", NodeMonitorState: "idle",
			InstanceAvailability: "up", InstanceProvisioned: "true", InstanceMonitorState: "idle"},
		{Node: "node-c", Reported: true, NodeMonitorState: "idle",
			InstanceAvailability: "down", InstanceProvisioned: "false", InstanceFrozenAt: "2026-11-30T07:00:00Z", InstanceFrozenScope: "object", InstanceStoppedAt: "2026-11-30T08:00:00Z", InstanceMonitorState: "start failed",
			InstanceStartBlockers: []NodePeerStartBlocker{{RID: "disk#2", Reason: "drbd r1 disk Diskless"}, {RID: "disk#1", Reason: "drbd r0 disk Outdated", Resync: true}}},
		{Node: "node-d"},
	}
	for i, peer := range ha.Peers {
		if !reflect.DeepEqual(peer, want[i]) {
			t.Errorf("peer %d = %+v, want %+v", i, peer, want[i])
		}
	}
	// The instance not frozen, the node of node-c and the instance of node-b,
	// not frozen either, tell no scope of a freeze.
	unfrozenHA := ha
	unfrozenHA.Peers = nil
	for name, value := range map[string]any{"ha": unfrozenHA, "peer node-b": ha.Peers[0], "peer node-c": ha.Peers[1]} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		unfrozen := map[string]string{"ha": `"frozen_scope"`, "peer node-b": `"instance_frozen_scope"`, "peer node-c": `"node_frozen_scope"`}[name]
		if strings.Contains(string(encoded), unfrozen) {
			t.Errorf("%s = %s, holds %s while not frozen", name, encoded, unfrozen)
		}
		if name == "peer node-b" && strings.Contains(string(encoded), "start_blockers") {
			t.Errorf("%s = %s, holds start blockers while its instance has none", name, encoded)
		}
	}
}

// nodeInstancesFleet is a cluster of nodes node-000.. whose node-000 holds
// count services, each of a scope of every node.
func nodeInstancesFleet(count, nodes int) string {
	var names []string
	for i := range nodes {
		names = append(names, fmt.Sprintf(`"node-%03d-%s"`, i, strings.Repeat("x", 12)))
	}
	scope := strings.Join(names, ",")
	var instances, peerInstances []string
	// Every peer instance holds more blockers than one peer gives, each of
	// a resource id and a reason longer than their bounds, of the rune JSON
	// writes on the most bytes.
	var resources []string
	for i := range maxPeerStartBlockers + 1 {
		resources = append(resources, fmt.Sprintf(`"disk#%d-%s": {"status": "stdby down", "start_blocker": {"reason": %q, "resync": true, "path": "namespace/vol/volume-name"}}`, i, strings.Repeat("<", 20), strings.Repeat("<", maxPeerBlockerReasonBytes)))
	}
	blockers := strings.Join(resources, ",")
	for i := range count {
		path := fmt.Sprintf("namespace-%03d/svc/service-%03d", i, i)
		instances = append(instances, fmt.Sprintf(`%q: {"status": {"avail": "up", "overall": "up", "provisioned": "true", "frozen_at": "2026-12-01T09:00:00Z", "frozen_scope": "instance", "stopped_at": "2026-12-01T09:00:00Z"}, "monitor": {"state": "start failed", "global_expect": "placed", "local_expect": "started"}, "config": {"scope": [%s], "orchestrate": "ha", "topology": "failover"}}`, path, scope))
		peerInstances = append(peerInstances, fmt.Sprintf(`%q: {"status": {"avail": "stdby down", "overall": "stdby down", "provisioned": "mixed", "frozen_at": "2026-12-01T09:00:00Z", "frozen_scope": "instance", "stopped_at": "2026-12-01T09:00:00Z", "resources": {%s}}, "monitor": {"state": "start failed"}}`, path, blockers))
	}
	var nodeEntries []string
	for i, name := range names {
		held := strings.Join(peerInstances, ",")
		if i == 0 {
			held = strings.Join(instances, ",")
		}
		nodeEntries = append(nodeEntries, fmt.Sprintf(`%s: {"status": {"agent": "v3", "frozen_at": "2026-12-01T09:00:00Z", "frozen_scope": "cluster"}, "monitor": {"state": "maintenance"}, "instance": {%s}}`, name, held))
	}
	return `{"cluster": {"config": {"nodes": [` + scope + `]}, "node": {` + strings.Join(nodeEntries, ",") + `}}}`
}

func TestReadNodeStatusBoundsItsInstances(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: nodeInstancesFleet(maxNodeStatusInstances+5, 2)})
	status, err := service.ReadNodeStatus(context.Background(), "node-000-xxxxxxxxxxxx", true)
	if err != nil {
		t.Fatalf("read node status: %v", err)
	}
	list := status.Instances
	if list.Total != maxNodeStatusInstances+5 || list.Count != maxNodeStatusInstances || !list.Truncated ||
		list.Items[0].Path != "namespace-000/svc/service-000" || list.Items[maxNodeStatusInstances-1].Path != "namespace-199/svc/service-199" {
		t.Errorf("total %d count %d truncated %v first %q last %q", list.Total, list.Count, list.Truncated,
			list.Items[0].Path, list.Items[len(list.Items)-1].Path)
	}
}

func TestReadNodeStatusBoundsThePeersOfOneInstance(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: nodeInstancesFleet(1, maxNodeInstancePeers+6)})
	status, err := service.ReadNodeStatus(context.Background(), "node-000-xxxxxxxxxxxx", true)
	if err != nil {
		t.Fatalf("read node status: %v", err)
	}
	item := status.Instances.Items[0]
	if item.ScopeTotal != maxNodeInstancePeers+6 || len(item.Peers) != maxNodeInstancePeers || !item.PeersTruncated || !status.Instances.PeersTruncated {
		t.Errorf("scope total %d, peers %d, truncated %v / %v", item.ScopeTotal, len(item.Peers), item.PeersTruncated, status.Instances.PeersTruncated)
	}
}

// A peer gives at most maxPeerStartBlockers blockers, sorted by resource id,
// each reason bounded, the list saying blockers were left out.
func TestReadNodeStatusBoundsTheStartBlockersOfAPeer(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: nodeInstancesFleet(1, 2)})
	status, err := service.ReadNodeStatus(context.Background(), "node-000-xxxxxxxxxxxx", true)
	if err != nil {
		t.Fatalf("read node status: %v", err)
	}
	peer := status.Instances.Items[0].Peers[0]
	if len(peer.InstanceStartBlockers) != maxPeerStartBlockers || !status.Instances.StartBlockersTruncated {
		t.Fatalf("peer blockers %d, truncated %v", len(peer.InstanceStartBlockers), status.Instances.StartBlockersTruncated)
	}
	first := peer.InstanceStartBlockers[0]
	encoded, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.HasPrefix(first.RID, "disk#0-<") || !strings.HasSuffix(first.RID, "…") || !first.Resync || !strings.HasSuffix(first.Reason, "…") ||
		len(encoded) > len(`{"rid":"","reason":"","resync":true}`)+maxPeerBlockerRIDBytes+maxPeerBlockerReasonBytes {
		t.Errorf("first blocker = %s, want disk#0 with its resource id and reason bounded", encoded)
	}
	if !status.Instances.Items[0].StartBlockersTruncated {
		t.Errorf("instance = %+v, want its blockers told cut", status.Instances.Items[0])
	}
}

// nodeBlockersFleet is a cluster of node-a, holding count services of a
// scope of node-a and node-b, and node-b, whose instance of each holds
// blockers start blockers.
func nodeBlockersFleet(count, blockers int) string {
	var held, peer []string
	for i := range count {
		path := fmt.Sprintf("ns/svc/s%03d", i)
		held = append(held, fmt.Sprintf(`%q: {"status": {"avail": "up"}, "monitor": {"state": "idle"}, "config": {"scope": ["node-a", "node-b"], "orchestrate": "ha", "topology": "failover"}}`, path))
		var resources []string
		for j := range blockers {
			resources = append(resources, fmt.Sprintf(`"disk#%d": {"status": "stdby up", "start_blocker": {"reason": "drbd r%d disk Outdated", "resync": true}}`, j, j))
		}
		peer = append(peer, fmt.Sprintf(`%q: {"status": {"avail": "stdby up", "resources": {%s}}, "monitor": {"state": "idle"}}`, path, strings.Join(resources, ",")))
	}
	return `{"cluster": {"config": {"nodes": ["node-a", "node-b"]}, "node": {
		"node-a": {"status": {"agent": "v3"}, "monitor": {"state": "idle"}, "instance": {` + strings.Join(held, ",") + `}},
		"node-b": {"status": {"agent": "v3"}, "monitor": {"state": "idle"}, "instance": {` + strings.Join(peer, ",") + `}}}}}`
}

// The budget of the blockers of all the peers: spent, the instances past it
// tell theirs cut, a peer giving none then proving nothing; spent in part,
// the last peer gives what remains; exactly spent, nothing is told cut.
func TestReadNodeStatusSpendsTheBudgetOfTheStartBlockers(t *testing.T) {
	for _, test := range []struct {
		name                    string
		count, blockers         int
		given, cutFrom, lastGot int
	}{
		{name: "spent", count: 60, blockers: 1, given: maxNodeStatusBlockers, cutFrom: maxNodeStatusBlockers, lastGot: 0},
		{name: "spent in part", count: 17, blockers: 3, given: maxNodeStatusBlockers, cutFrom: 16, lastGot: 2},
		{name: "exactly spent", count: 10, blockers: maxPeerStartBlockers, given: maxNodeStatusBlockers, cutFrom: 10, lastGot: maxPeerStartBlockers},
	} {
		t.Run(test.name, func(t *testing.T) {
			status, err := New(&fakeJSONGetter{t: t, payload: nodeBlockersFleet(test.count, test.blockers)}).ReadNodeStatus(context.Background(), "node-a", true)
			if err != nil {
				t.Fatalf("read node status: %v", err)
			}
			given := 0
			for i, item := range status.Instances.Items {
				got := len(item.Peers[0].InstanceStartBlockers)
				given += got
				if item.StartBlockersTruncated != (i >= test.cutFrom) {
					t.Errorf("instance %d: %d blockers, told cut %v", i, got, item.StartBlockersTruncated)
				}
			}
			last := status.Instances.Items[len(status.Instances.Items)-1]
			if given != test.given || len(last.Peers[0].InstanceStartBlockers) != test.lastGot || status.Instances.StartBlockersTruncated != (test.cutFrom < test.count) {
				t.Errorf("%d blockers given, the last instance %d, the list told cut %v", given, len(last.Peers[0].InstanceStartBlockers), status.Instances.StartBlockersTruncated)
			}
		})
	}
}

// An instance whose first peer has blockers cut tells it, though its last
// peer has none.
func TestReadNodeStatusTellsTheBlockersOfAnyPeerCut(t *testing.T) {
	var resources []string
	for j := range maxPeerStartBlockers + 1 {
		resources = append(resources, fmt.Sprintf(`"disk#%d": {"start_blocker": {"reason": "drbd r%d disk Outdated", "resync": true}}`, j, j))
	}
	payload := `{"cluster": {"config": {"nodes": ["node-a", "node-b", "node-c"]}, "node": {
		"node-a": {"status": {"agent": "v3"}, "instance": {"ns/svc/s": {"status": {"avail": "up"}, "config": {"scope": ["node-a", "node-b", "node-c"]}}}},
		"node-b": {"status": {"agent": "v3"}, "instance": {"ns/svc/s": {"status": {"avail": "stdby up", "resources": {` + strings.Join(resources, ",") + `}}}}},
		"node-c": {"status": {"agent": "v3"}, "instance": {"ns/svc/s": {"status": {"avail": "stdby up", "resources": {"ip#1": {}}}}}}}}}`
	status, err := New(&fakeJSONGetter{t: t, payload: payload}).ReadNodeStatus(context.Background(), "node-a", true)
	if err != nil {
		t.Fatalf("read node status: %v", err)
	}
	item := status.Instances.Items[0]
	if len(item.Peers) != 2 || len(item.Peers[0].InstanceStartBlockers) != maxPeerStartBlockers || item.Peers[1].InstanceStartBlockers != nil || !item.StartBlockersTruncated {
		t.Errorf("instance = %+v, want node-b cut and told so", item)
	}
}

// A text is kept whole up to its bound in bytes as JSON encodes it, and cut
// with … past it, whatever runes it holds.
func TestBoundJSONText(t *testing.T) {
	for _, text := range []string{
		strings.Repeat("a", 240), strings.Repeat("a", 241), strings.Repeat("<", 40), strings.Repeat("<", 41),
		strings.Repeat("😀", 60), strings.Repeat("😀", 61), strings.Repeat(`"`, 120), strings.Repeat(`"`, 121), "\u2028\u2029&>",
	} {
		bounded := boundJSONText(text, 240)
		if text == strings.Repeat("a", 241) && bounded != strings.Repeat("a", 237)+"…" {
			t.Errorf("241 ASCII runes bounded to %q, want 237 and …, 240 bytes", bounded)
		}
		encoded, err := json.Marshal(bounded)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		whole, _ := json.Marshal(text)
		if len(encoded)-2 > 240 || (len(whole)-2 <= 240) != (bounded == text) || (bounded != text && (!strings.HasSuffix(bounded, "…") || len(encoded)-2 < 240-6-len("…"))) {
			t.Errorf("%q: bounded to %d bytes, %q", text[:min(len(text), 12)], len(encoded)-2, bounded[max(0, len(bounded)-8):])
		}
	}
}

// The worst case, 200 instances of a scope of 60 nodes, every field set: the
// budget of the peers keeps the result small for the agent.
func TestReadNodeStatusBoundsItsSize(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: nodeInstancesFleet(maxNodeStatusInstances, 60)})
	status, err := service.ReadNodeStatus(context.Background(), "node-000-xxxxxxxxxxxx", true)
	if err != nil {
		t.Fatalf("read node status: %v", err)
	}
	peers := 0
	for _, item := range status.Instances.Items {
		peers += len(item.Peers)
	}
	encoded, err := json.Marshal(status)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if peers != maxNodeStatusPeers || !status.Instances.PeersTruncated || len(encoded) > 256*1024 {
		t.Errorf("peers %d (want %d), truncated %v, %d bytes (want at most 256 KiB)", peers, maxNodeStatusPeers, status.Instances.PeersTruncated, len(encoded))
	}
	blockers := 0
	for _, item := range status.Instances.Items {
		for _, peer := range item.Peers {
			blockers += len(peer.InstanceStartBlockers)
		}
	}
	if blockers != maxNodeStatusBlockers || !status.Instances.StartBlockersTruncated {
		t.Errorf("start blockers %d (want %d), truncated %v", blockers, maxNodeStatusBlockers, status.Instances.StartBlockersTruncated)
	}
	t.Logf("worst case: %d bytes", len(encoded))
}
