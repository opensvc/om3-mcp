package core

import (
	"context"
	"testing"
)

// The agent of a node, its arbitrators and the peers of its heartbeats are
// read as each release of om3 names them. A daemon gives every node in its
// own format. The shapes are the ones core/node and daemon/daemonsubsystem of
// om3 give at the tags named.
func TestStatusOfEveryDaemonRelease(t *testing.T) {
	const daemon = `"daemon":{"heartbeat":{"streams":[{"id":"hb#1.rx","state":"running","`
	const beating = `":{"peer1":{"desc":"d","is_beating":true}}}]}}`
	const arbitrator = `":{"arb1":{"url":"https://arb1","status":"up","weight":1}}`
	for _, release := range []struct {
		version, api string
		compat       int
		node         string
	}{
		{"v3.0.0-rc76", "8", 1, `{"status":{"agent":"v3.0.0-rc76","api":8,"compat":1,"arbitrators` + arbitrator + `},` + daemon + `peers` + beating + `}`},
		{"v3.0.0-rc80", "4.9.0", 3, `{"status":{"agent":"v3.0.0-rc80","api_version":"4.9.0","compat":3,"arbitrators` + arbitrator + `},` + daemon + `peers` + beating + `}`},
		{"v3.0.3", "5.0.1", 3, `{"agent":{"version":"v3.0.3","api":"5.0.1","config_compat":3,"data_compat":2},"status":{"arbitrator` + arbitrator + `},` + daemon + `peer` + beating + `}`},
	} {
		t.Run(release.version, func(t *testing.T) {
			service := New(&fakeJSONGetter{t: t, payload: `{"cluster":{"config":{"nodes":["n1"]},"node":{"n1":` + release.node + `}}}`})
			cluster, err := service.GetClusterStatus(context.Background(), GetClusterStatusOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if len(cluster.Nodes.Items) != 1 {
				t.Fatalf("got %d nodes, want 1", len(cluster.Nodes.Items))
			}
			status := cluster.Nodes.Items[0].Status
			if status.AgentVersion != release.version || status.APIVersion != release.api || status.Compat != release.compat || status.DataIgnored {
				t.Errorf("cluster status gives %+v", status)
			}
			if a := status.Arbitrators.Items; len(a) != 1 || a[0].Name != "arb1" || a[0].Status != "up" {
				t.Errorf("arbitrators %+v", a)
			}

			node, err := service.GetNodeStatus(context.Background(), "n1")
			if err != nil {
				t.Fatal(err)
			}
			if node.Status.AgentVersion != release.version || node.Status.APIVersion != release.api || node.Status.Compat != release.compat || node.Status.DataIgnored {
				t.Errorf("node status gives %+v", node.Status)
			}
			if p := node.Heartbeat.Streams.Items[0].Peers.Items; len(p) != 1 || p[0].Name != "peer1" || !p[0].IsBeating {
				t.Errorf("heartbeat peers %+v", p)
			}
		})
	}
}

// During an upgrade from rc80 to v3.0.3, each side ignores the data of the
// other: a v3.0.3 node read through rc80 keeps the version of before its
// upgrade, a rc80 node read through v3.0.3 has none.
func TestStatusOfANodeWhoseDataIsIgnored(t *testing.T) {
	const messages = `"daemon":{"heartbeat":{"last_messages":[{"from":"n1","type":"patch","data_compat":`
	for name, test := range map[string]struct {
		payload, version string
		compat           int
	}{
		"read through rc80": {`"n1":{"status":{"agent":"v3.0.0-rc80"},` + messages + `1,"is_ignored":false},{"from":"n2","type":"full","data_compat":2,"is_ignored":true}]}}},
			"n2":{"status":{"agent":"v3.0.0-rc80"},` + messages + `1,"is_ignored":false}]}}}`, "v3.0.0-rc80", 2},
		"read through v3.0.3": {`"n1":{"agent":{"version":"v3.0.3","data_compat":2},` + messages + `2,"is_ignored":false},{"from":"n2","type":"full","data_compat":1,"is_ignored":true}]}}},
			"n2":{"agent":{"data_compat":1}}`, "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			service := New(&fakeJSONGetter{t: t, payload: `{"daemon":{"nodename":"n1"},"cluster":{"config":{"nodes":["n1","n2"]},"node":{` + test.payload + `}}}`})
			node, err := service.GetNodeStatus(context.Background(), "n2")
			if err != nil {
				t.Fatal(err)
			}
			if s := node.Status; !s.DataIgnored || s.DataCompat != test.compat || s.AgentVersion != test.version {
				t.Errorf("node status gives %+v", s)
			}
			cluster, err := service.GetClusterStatus(context.Background(), GetClusterStatusOptions{})
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range cluster.Nodes.Items {
				if item.Status.DataIgnored != (item.Name == "n2") {
					t.Errorf("%s: data ignored %t", item.Name, item.Status.DataIgnored)
				}
			}
			if m := cluster.Nodes.Items[0].Heartbeat.LastMessages.Items; len(m) != 2 || m[0].IsIgnored || !m[1].IsIgnored || m[1].DataCompat != test.compat {
				t.Errorf("last messages %+v", m)
			}
		})
	}
}
