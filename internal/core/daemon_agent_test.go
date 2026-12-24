package core

import (
	"context"
	"testing"
)

// The agent of a node, its arbitrators and the peers of its heartbeats are
// read as each release of om3 names them, node by node: a cluster being
// upgraded holds nodes of several. The shapes are the ones core/node and
// daemon/daemonsubsystem of om3 give at the tags named.
func TestStatusOfEveryDaemonRelease(t *testing.T) {
	const daemon = `"daemon":{"heartbeat":{"streams":[{"id":"hb#1.rx","state":"running","`
	const beating = `":{"peer1":{"desc":"d","is_beating":true}}}]}}`
	const arbitrator = `":{"arb1":{"url":"https://arb1","status":"up","weight":1}}`
	nodes := map[string]struct{ raw, version, api string }{
		"rc76": {`{"status":{"agent":"v3.0.0-rc76","api":8,"compat":2,"arbitrators` + arbitrator + `},` + daemon + `peers` + beating + `}`, "v3.0.0-rc76", "8"},
		"rc80": {`{"status":{"agent":"v3.0.0-rc80","api_version":"4.9.0","compat":2,"arbitrators` + arbitrator + `},` + daemon + `peers` + beating + `}`, "v3.0.0-rc80", "4.9.0"},
		"v303": {`{"agent":{"version":"v3.0.3","api":"5.0.1","config_compat":2,"data_compat":2},"status":{"arbitrator` + arbitrator + `},` + daemon + `peer` + beating + `}`, "v3.0.3", "5.0.1"},
	}
	payload := `{"cluster":{"config":{"nodes":["rc76","rc80","v303"]},"node":{"rc76":` + nodes["rc76"].raw + `,"rc80":` + nodes["rc80"].raw + `,"v303":` + nodes["v303"].raw + `}}}`
	service := New(&fakeJSONGetter{t: t, payload: payload})

	cluster, err := service.GetClusterStatus(context.Background(), GetClusterStatusOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(cluster.Nodes.Items) != len(nodes) {
		t.Fatalf("got %d nodes, want %d", len(cluster.Nodes.Items), len(nodes))
	}
	for _, item := range cluster.Nodes.Items {
		want := nodes[item.Name]
		if item.Status.AgentVersion != want.version || item.Status.APIVersion != want.api || item.Status.Compat != 2 {
			t.Errorf("%s: cluster status gives agent %q, api %q, compat %d", item.Name, item.Status.AgentVersion, item.Status.APIVersion, item.Status.Compat)
		}
		if a := item.Status.Arbitrators.Items; len(a) != 1 || a[0].Name != "arb1" || a[0].Status != "up" {
			t.Errorf("%s: arbitrators %+v", item.Name, a)
		}

		node, err := service.GetNodeStatus(context.Background(), item.Name)
		if err != nil {
			t.Fatal(err)
		}
		if node.Status.AgentVersion != want.version || node.Status.APIVersion != want.api || node.Status.Compat != 2 {
			t.Errorf("%s: node status gives %+v", item.Name, node.Status)
		}
		if p := node.Heartbeat.Streams.Items[0].Peers.Items; len(p) != 1 || p[0].Name != "peer1" || !p[0].IsBeating {
			t.Errorf("%s: heartbeat peers %+v", item.Name, p)
		}
	}
}

// A node whose data the daemon answering ignores, of another data level, is
// known by its agent alone.
func TestStatusOfANodeKnownByItsAgentAlone(t *testing.T) {
	service := New(&fakeJSONGetter{t: t, payload: `{"cluster":{"config":{"nodes":["n1"]},"node":{"n1":{"agent":{"version":"v3.0.3","api":"5.0.1"}}}}}`})
	node, err := service.GetNodeStatus(context.Background(), "n1")
	if err != nil {
		t.Fatal(err)
	}
	if node.Status.AgentVersion != "v3.0.3" {
		t.Errorf("agent version %q", node.Status.AgentVersion)
	}
}
