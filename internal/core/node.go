package core

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxNodeStatusConfiguredPeers = 200

type NodeStatus struct {
	Provenance Provenance            `json:"provenance" jsonschema:"API source and MCP collection time of this result"`
	Node       string                `json:"node" jsonschema:"the exact OpenSVC node name selected from the cluster status"`
	Membership NodeMembershipFacts   `json:"membership" jsonschema:"factual cluster configuration context for the selected node and its configured peers"`
	Status     NodeReportedStatus    `json:"status" jsonschema:"the node status last published by OpenSVC"`
	Monitor    NodeMonitorStatus     `json:"monitor" jsonschema:"the node monitor state last published by OpenSVC"`
	Stats      *NodeCapacityStats    `json:"stats" jsonschema:"published node capacity statistics, or null when unavailable"`
	Policy     *NodeCapacityPolicy   `json:"policy" jsonschema:"configured memory and swap availability thresholds, or null when unavailable"`
	Config     *NodeConfigFacts      `json:"config" jsonschema:"the environment, labels and grace periods the node configuration sets, or null when unavailable"`
	Heartbeat  *HeartbeatFacts       `json:"heartbeat" jsonschema:"bounded heartbeat facts reported by OpenSVC, or null when unavailable"`
	Daemon     NodeDaemon            `json:"daemon" jsonschema:"the daemon process and subsystem facts the node last published"`
	Instances  *NodeHeldInstanceList `json:"instances,omitempty" jsonschema:"with instances asked: the instances the node holds, with the scope of their object and its other nodes"`
}

// maxNodeStatusInstances bounds the instances get_node_status gives,
// maxNodeInstancePeers the other nodes of the scope of each,
// maxNodeStatusPeers the other nodes of all of them, maxPeerStartBlockers
// the start blockers of the instance of one of them, maxNodeStatusBlockers
// those of all of them, and maxPeerBlockerReasonBytes and maxPeerBlockerRIDBytes
// the bytes of the reason and of the resource id of each, as JSON encodes
// them: the result stays under 256 KiB whatever the size of the cluster and
// the text of the daemon.
const (
	maxNodeStatusInstances    = 200
	maxNodeInstancePeers      = 50
	maxNodeStatusPeers        = 400
	maxPeerStartBlockers      = 5
	maxNodeStatusBlockers     = 50
	maxPeerBlockerReasonBytes = 240
	maxPeerBlockerRIDBytes    = 64
)

// NodeHeldInstanceList is the instances one node holds, as the cluster status
// publishes them to the caller, sorted by path: those of the svc and vol
// objects; the objects of every other kind, which run nothing, are left out.
type NodeHeldInstanceList struct {
	Total          int                `json:"total" jsonschema:"instances of svc and vol objects the node holds among the namespaces the caller may read, before the limit"`
	Count          int                `json:"count" jsonschema:"instances returned"`
	Items          []NodeHeldInstance `json:"items" jsonschema:"the instances, sorted by object path"`
	Truncated      bool               `json:"truncated" jsonschema:"whether instances were left out after 200; list_object_instances reads the others"`
	PeersTruncated bool               `json:"peers_truncated" jsonschema:"whether the other nodes of some instances were left out, after 50 for one instance or 400 for all"`
	// StartBlockersTruncated tells the blockers of the peers left out.
	StartBlockersTruncated bool `json:"start_blockers_truncated" jsonschema:"whether start blockers of the peers were left out, after 5 for one peer or 50 for all: the start_blockers_truncated of each instance tells which; list_object_resources with the path and the node reads them all"`
}

// NodeHeldInstance is one instance of the node and what the cluster status
// tells of its object, and of the other nodes of its scope.
type NodeHeldInstance struct {
	Path           string                 `json:"path" jsonschema:"the object path"`
	Kind           string                 `json:"kind" jsonschema:"the object kind: svc, which a drain shuts down, or vol, which it does not"`
	Availability   string                 `json:"availability" jsonschema:"the availability status of the instance on this node"`
	Overall        string                 `json:"overall" jsonschema:"the overall status of the instance on this node"`
	Provisioned    string                 `json:"provisioned" jsonschema:"whether the instance is provisioned on this node"`
	FrozenAt       string                 `json:"frozen_at,omitempty" jsonschema:"when the instance was frozen; absent when it is not"`
	FrozenScope    string                 `json:"frozen_scope,omitempty" jsonschema:"what froze a frozen instance: object for a freeze of the object, instance for a freeze of this instance alone, or one frozen before the freeze of the object; absent when not frozen, or with a daemon that does not report it"`
	StoppedAt      string                 `json:"stopped_at,omitempty" jsonschema:"when the instance was stopped on purpose; absent when it was not, or with a daemon that does not report it"`
	MonitorState   string                 `json:"monitor_state" jsonschema:"the monitor state of the instance, such as idle or start failed"`
	GlobalExpect   string                 `json:"global_expect,omitempty" jsonschema:"the cluster-wide target of the object"`
	LocalExpect    string                 `json:"local_expect,omitempty" jsonschema:"the local target of the instance"`
	Orchestrate    string                 `json:"orchestrate" jsonschema:"the orchestration mode of the object: ha, start or no"`
	Topology       string                 `json:"topology" jsonschema:"the topology of the object: failover or flex"`
	ScopeTotal     int                    `json:"scope_total" jsonschema:"the nodes of the object scope, this node included"`
	Peers          []NodeHeldInstancePeer `json:"peers" jsonschema:"the other nodes of the scope, sorted by name"`
	PeersTruncated bool                   `json:"peers_truncated,omitempty" jsonschema:"whether other nodes of the scope were left out"`
	// StartBlockersTruncated tells the instances some peer of which may hold
	// more blockers than given, or blockers not given at all.
	StartBlockersTruncated bool `json:"start_blockers_truncated,omitempty" jsonschema:"whether start blockers of peers of this instance were left out: a peer giving no instance_start_blockers then proves nothing; list_object_resources with the path and the node reads them all"`
}

// NodeHeldInstancePeer is another node of the scope of an object: the facts
// the daemon reads to start the object there, the node and the instance it
// holds.
type NodeHeldInstancePeer struct {
	Node                 string `json:"node" jsonschema:"the node name"`
	Reported             bool   `json:"reported" jsonschema:"whether the node publishes a status in the cluster status"`
	NodeFrozenAt         string `json:"node_frozen_at,omitempty" jsonschema:"when the node was frozen; absent when it is not"`
	NodeFrozenScope      string `json:"node_frozen_scope,omitempty" jsonschema:"what froze a frozen node: cluster for a freeze of the cluster, node for a freeze of this node alone, or one frozen before the freeze of the cluster; absent when not frozen, or with a daemon that does not report it"`
	NodeMonitorState     string `json:"node_monitor_state,omitempty" jsonschema:"the monitor state of the node, such as idle"`
	InstanceAvailability string `json:"instance_availability,omitempty" jsonschema:"the availability status of the instance on that node; absent when it holds none"`
	InstanceProvisioned  string `json:"instance_provisioned,omitempty" jsonschema:"whether the instance is provisioned on that node"`
	InstanceFrozenAt     string `json:"instance_frozen_at,omitempty" jsonschema:"when the instance on that node was frozen; absent when it is not"`
	InstanceFrozenScope  string `json:"instance_frozen_scope,omitempty" jsonschema:"what froze a frozen instance: object for a freeze of the object, instance for a freeze of this instance alone, or one frozen before the freeze of the object; absent when not frozen, or with a daemon that does not report it"`
	InstanceStoppedAt    string `json:"instance_stopped_at,omitempty" jsonschema:"when the instance on that node was stopped on purpose; absent when it was not"`
	InstanceMonitorState string `json:"instance_monitor_state,omitempty" jsonschema:"the monitor state of the instance on that node, such as idle or start failed"`
	// InstanceStartBlockers are what would refuse a start of the resources
	// of the instance on that node now. Only a switch reads them: it waits
	// there for those a resync lifts, and is refused the others at once; a
	// drain, a giveback or an ha failover does not wait for them.
	InstanceStartBlockers []NodePeerStartBlocker `json:"instance_start_blockers,omitempty" jsonschema:"what would refuse a start of resources of the instance on that node now, those no resync lifts first, then by resource id; absent when nothing would, from daemons before v3.0.0-rc51, or when left out, which the start_blockers_truncated of the instance tells. Only switch_object reads them: it waits for those a resync lifts and is refused the others at once; a drain, a giveback or an ha failover does not wait for them, the start failing there"`
}

// NodePeerStartBlocker is what would refuse a start of one resource of the
// instance of a peer now, its resource id and reason bounded.
type NodePeerStartBlocker struct {
	RID    string `json:"rid" jsonschema:"the resource id, at most 64 bytes as encoded in JSON, a cut one ending with …"`
	Reason string `json:"reason" jsonschema:"what blocks the start, as the daemon says it, such as drbd r0 disk Outdated (peers: node-a Connected Established UpToDate), at most 240 bytes as encoded in JSON: a cut reason ends with …, and list_object_resources gives it whole"`
	Resync bool   `json:"resync" jsonschema:"whether a resync from another node holding the data up to date lifts it: a switch_object to that node waits for that resync, and is refused at once when false or when no other node holds the data up to date"`
}

// NodeConfigFacts are node configuration values the node publishes in the
// cluster status: its environment, the labels object node selectors match,
// and the periods its daemon waits on.
type NodeConfigFacts struct {
	Env                      string            `json:"env" jsonschema:"the node environment, such as PRD or TST"`
	Labels                   map[string]string `json:"labels" jsonschema:"the node labels, matched by the node selectors of objects; at most 100, values limited to 1024 characters"`
	LabelsTruncated          bool              `json:"labels_truncated" jsonschema:"whether labels were omitted after 100 entries or values shortened"`
	MaintenanceGracePeriodNS int64             `json:"maintenance_grace_period_ns" jsonschema:"how long a daemon keeps the data of a peer in maintenance, and does not take over its instances, in nanoseconds"`
	RejoinGracePeriodNS      int64             `json:"rejoin_grace_period_ns" jsonschema:"how long a starting daemon stays in rejoin state, with orchestration not allowed, waiting for a heartbeat from every peer, in nanoseconds"`
	ReadyPeriodNS            int64             `json:"ready_period_ns" jsonschema:"how long the daemon waits before starting an instance in ready state, during which a peer can preempt the start, in nanoseconds"`
}

type NodeMembershipFacts struct {
	IsConfigured    bool         `json:"is_configured" jsonschema:"whether the selected node name is present in the cluster configuration"`
	ConfiguredPeers NodeNameList `json:"configured_peers" jsonschema:"bounded distinct configured node names other than the selected node"`
}

type NodeNameList struct {
	Total     int      `json:"total" jsonschema:"number of distinct configured peer node names before limiting"`
	Count     int      `json:"count" jsonschema:"number of configured peer node names returned"`
	Items     []string `json:"items" jsonschema:"configured peer node names sorted by exact name"`
	Truncated bool     `json:"truncated" jsonschema:"whether configured peer node names were omitted after the 200-entry limit"`
}

type NodeReportedStatus struct {
	AgentVersion string `json:"agent_version" jsonschema:"the OpenSVC agent version reported by this node"`
	APIVersion   string `json:"api_version" jsonschema:"the version of the API its daemon serves, such as 5.0.1; a plain number from daemons before v3.0.0-rc77"`
	Compat       int    `json:"compat_version" jsonschema:"the level of the configurations its agent reads"`
	DataCompat   int    `json:"data_compat,omitempty" jsonschema:"the level of the format of the data its daemon exchanges with the others; absent when not known, or from daemons before v3.0.0-rc79"`
	DataIgnored  bool   `json:"data_ignored,omitempty" jsonschema:"true when the daemon answering, provenance.served_by, ignores the data of this node, of another level than its own, as during an upgrade across levels: what it gives of the node, its agent_version, its status and its instances, may be old or empty; absent otherwise"`
	IsLeader     bool   `json:"is_leader" jsonschema:"whether the node reports itself as cluster leader"`
	IsOverloaded bool   `json:"is_overloaded" jsonschema:"whether the node reports overload"`
	BootedAt     string `json:"booted_at" jsonschema:"the node boot timestamp reported by OpenSVC"`
	FrozenAt     string `json:"frozen_at" jsonschema:"the node freeze timestamp reported by OpenSVC"`
	FrozenScope  string `json:"frozen_scope,omitempty" jsonschema:"what froze a frozen node: cluster for a freeze of the cluster, node for a freeze of this node alone, or one frozen before the freeze of the cluster; absent when not frozen, or with a daemon that does not report it"`
}

type NodeMonitorStatus struct {
	State               string `json:"state" jsonschema:"the current node monitor state reported by OpenSVC"`
	GlobalExpect        string `json:"global_expect" jsonschema:"the cluster-wide target state for this node"`
	LocalExpect         string `json:"local_expect" jsonschema:"the local target state for this node"`
	OrchestrationID     string `json:"orchestration_id" jsonschema:"the current node orchestration identifier, if any"`
	OrchestrationIsDone bool   `json:"orchestration_is_done" jsonschema:"whether the node orchestration reports completion"`
	UpdatedAt           string `json:"updated_at" jsonschema:"the node monitor update timestamp reported by OpenSVC"`
}

type NodeCapacityStats struct {
	Load15M      float64 `json:"load_15m" jsonschema:"published fifteen-minute system load"`
	MemAvailPct  int     `json:"mem_available_pct" jsonschema:"available physical memory as a percentage"`
	MemTotalMB   uint64  `json:"mem_total_mb" jsonschema:"total physical memory in megabytes"`
	Score        int     `json:"score" jsonschema:"OpenSVC node capacity score"`
	SwapAvailPct int     `json:"swap_available_pct" jsonschema:"available swap as a percentage"`
	SwapTotalMB  uint64  `json:"swap_total_mb" jsonschema:"total swap capacity in megabytes"`
}

type NodeCapacityPolicy struct {
	MinAvailMemPct  int `json:"min_avail_mem_pct" jsonschema:"configured minimum available physical memory percentage; zero disables this check"`
	MinAvailSwapPct int `json:"min_avail_swap_pct" jsonschema:"configured minimum available swap percentage; zero disables this check"`
}

type GetNodeLogsOptions struct {
	Node            string
	Lines           int
	Component       string
	ExecID          string
	SessionID       string
	OrchestrationID string
	// Path keeps the entries of one object, MinLevel those of this level and
	// of the more severe ones.
	Path     string
	MinLevel string
	LogWindow
	// env are the variables given to the run whose journal is read, masked.
	env []string
}

type NodeLogList struct {
	Provenance Provenance `json:"provenance" jsonschema:"API source and MCP collection time of this result"`
	Node       string     `json:"node" jsonschema:"the exact OpenSVC node whose journal was queried"`
	Component  string     `json:"component,omitempty" jsonschema:"the exact OpenSVC component filter when requested"`
	IDs        NodeLogIDs `json:"ids" jsonschema:"the daemon execution, session and orchestration id filters applied"`
	Path       string     `json:"path,omitempty" jsonschema:"the exact object path filter when requested"`
	MinLevel   string     `json:"min_level,omitempty" jsonschema:"the level filter when requested: error, or warn, which holds the errors too"`
	LogWindow
	Lines     int            `json:"lines" jsonschema:"the requested maximum number of recent log entries"`
	Count     int            `json:"count" jsonschema:"the number of bounded log entries returned"`
	Entries   []NodeLogEntry `json:"entries" jsonschema:"recent OpenSVC node log entries in chronological order"`
	Truncated bool           `json:"truncated" jsonschema:"whether older entries or message content were omitted by response bounds"`
}

type NodeLogEntry struct {
	Timestamp        string `json:"timestamp" jsonschema:"the OpenSVC log timestamp, or journald timestamp when absent"`
	Level            string `json:"level,omitempty" jsonschema:"the OpenSVC log level when provided"`
	Priority         string `json:"priority,omitempty" jsonschema:"the journald syslog priority when provided; 0 is most severe and 7 is debug"`
	Message          string `json:"message" jsonschema:"the bounded log message without raw journald metadata"`
	MessageTruncated bool   `json:"message_truncated" jsonschema:"whether this log message was shortened by MCP output bounds, or left out by the journal, being of more than 4096 bytes"`
	Component        string `json:"component,omitempty" jsonschema:"the OpenSVC package or component that emitted the entry"`
	SystemdUnit      string `json:"systemd_unit,omitempty" jsonschema:"the systemd unit recorded by journald when present"`
	ObjectPath       string `json:"object_path,omitempty" jsonschema:"the related OpenSVC object path when present"`
	ResourceID       string `json:"rid,omitempty" jsonschema:"the related OpenSVC resource id when present"`
	SessionID        string `json:"session_id,omitempty" jsonschema:"the related OpenSVC session id when present"`
	ExecID           string `json:"exec_id,omitempty" jsonschema:"the related OpenSVC daemon execution id when present"`
	EventID          string `json:"event_id,omitempty" jsonschema:"the related OpenSVC event id when present"`
	RequestID        string `json:"request_id,omitempty" jsonschema:"the related daemon API request id when present"`
	OrchestrationID  string `json:"orchestration_id,omitempty" jsonschema:"the related OpenSVC orchestration id when present"`
}

// NodeLogIDs are the ids the daemon stamps on what it runs: the execution, the
// session it belongs to, and the orchestration the session is a step of.
type NodeLogIDs struct {
	ExecID          string `json:"exec_id,omitempty" jsonschema:"the daemon execution id filter, in lower case"`
	SessionID       string `json:"session_id,omitempty" jsonschema:"the session id filter, in lower case"`
	OrchestrationID string `json:"orchestration_id,omitempty" jsonschema:"the orchestration id filter, in lower case"`
}

type daemonNodeLogEnvelope struct {
	daemonInstanceLogEnvelope
	Priority    string `json:"PRIORITY"`
	SystemdUnit string `json:"_SYSTEMD_UNIT"`
}

func (s *Service) GetNodeStatus(ctx context.Context, nodeName string) (NodeStatus, error) {
	return s.ReadNodeStatus(ctx, nodeName, false)
}

// ReadNodeStatus returns the status of one node, and with instances the
// instances it holds, from the same cluster status.
func (s *Service) ReadNodeStatus(ctx context.Context, nodeName string, instances bool) (NodeStatus, error) {
	if err := validateNodeTarget(nodeName); err != nil {
		return NodeStatus{}, err
	}

	clusterStatus, err := s.getClusterStatus(ctx)
	if err != nil {
		return NodeStatus{}, fmt.Errorf("get node status: %w", err)
	}
	node, reported := clusterStatus.Cluster.Node[nodeName]
	if !reported {
		if slices.Contains(clusterStatus.Cluster.Config.Nodes, nodeName) {
			return NodeStatus{}, fmt.Errorf("configured node %q has no published status data", nodeName)
		}
		return NodeStatus{}, fmt.Errorf("node %q is not present in the cluster status: get_cluster_status lists the nodes of the cluster", nodeName)
	}

	agent := agentOf(node.Agent, node.Status)
	dataCompat, dataIgnored := nodeData(clusterStatus, nodeName)
	result := NodeStatus{
		Node:       nodeName,
		Membership: nodeMembershipFacts(nodeName, clusterStatus.Cluster.Config.Nodes),
		Status: NodeReportedStatus{
			AgentVersion: agent.Version,
			APIVersion:   agent.API,
			Compat:       agent.ConfigCompat,
			DataCompat:   dataCompat,
			DataIgnored:  dataIgnored,
			IsLeader:     node.Status.IsLeader,
			IsOverloaded: node.Status.IsOverloaded,
			BootedAt:     node.Status.BootedAt,
			FrozenAt:     node.Status.FrozenAt,
			FrozenScope:  node.Status.FrozenScope,
		},
		Monitor: NodeMonitorStatus{
			State:               node.Monitor.State,
			GlobalExpect:        node.Monitor.GlobalExpect,
			LocalExpect:         node.Monitor.LocalExpect,
			OrchestrationID:     node.Monitor.OrchestrationID,
			OrchestrationIsDone: node.Monitor.OrchestrationIsDone,
			UpdatedAt:           node.Monitor.UpdatedAt,
		},
		Heartbeat: heartbeatFacts(node.Daemon.Heartbeat),
		Daemon:    NodeDaemon{PID: node.Daemon.PID, StartedAt: node.Daemon.StartedAt, Subsystems: daemonSubsystems(node.Daemon)},
	}
	if node.Stats != nil {
		result.Stats = &NodeCapacityStats{
			Load15M:      node.Stats.Load15M,
			MemAvailPct:  node.Stats.MemAvailPct,
			MemTotalMB:   node.Stats.MemTotalMB,
			Score:        node.Stats.Score,
			SwapAvailPct: node.Stats.SwapAvailPct,
			SwapTotalMB:  node.Stats.SwapTotalMB,
		}
	}
	if node.Config != nil {
		result.Policy = &NodeCapacityPolicy{
			MinAvailMemPct:  node.Config.MinAvailMemPct,
			MinAvailSwapPct: node.Config.MinAvailSwapPct,
		}
		result.Config = nodeConfigFacts(*node.Config)
	}
	if instances {
		result.Instances = nodeInstances(clusterStatus, nodeName)
	}
	result.Provenance = s.newProvenance()
	result.Provenance.ServedBy = servedBy(clusterStatus)
	return result, nil
}

// nodeInstances lists the instances of svc and vol objects the node
// publishes, with what the cluster status tells of their object and of the
// other nodes of its scope. The object record gives the orchestration, the
// topology and the scope, the instance configuration each one the record
// lacks. An instance publishing no configuration, monitor nor status is left
// out: the daemon keeps one so, all null, for each object deleted, which is
// no instance. Facts only: whether an object can run elsewhere is left to
// the reader.
func nodeInstances(status clusterStatusResponse, nodeName string) *NodeHeldInstanceList {
	held := status.Cluster.Node[nodeName].Instance
	kinds := make(map[string]string, len(held))
	paths := make([]string, 0, len(held))
	for path, instance := range held {
		if instance.Config == nil && instance.Monitor == nil && instance.Status == nil {
			continue
		}
		reference, err := parseClusterObjectReference(path)
		if err != nil || !slices.Contains(instanceActionKinds, reference.Kind) {
			continue
		}
		kinds[path] = reference.Kind
		paths = append(paths, path)
	}
	sort.Strings(paths)
	end := min(len(paths), maxNodeStatusInstances)
	list := &NodeHeldInstanceList{Total: len(paths), Items: make([]NodeHeldInstance, 0, end), Truncated: end < len(paths)}
	budget := maxNodeStatusPeers
	blockerBudget := maxNodeStatusBlockers
	for _, path := range paths[:end] {
		instance := held[path]
		item := NodeHeldInstance{Path: path, Kind: kinds[path], Peers: []NodeHeldInstancePeer{}}
		if instance.Status != nil {
			item.Availability = instance.Status.Availability
			item.Overall = instance.Status.Overall
			item.Provisioned = instance.Status.Provisioned
			item.FrozenAt = setTimeOrEmpty(instance.Status.FrozenAt)
			item.FrozenScope = instance.Status.FrozenScope
			item.StoppedAt = setTimeOrEmpty(instance.Status.StoppedAt)
		}
		if instance.Monitor != nil {
			item.MonitorState = instance.Monitor.State
			item.GlobalExpect = instance.Monitor.GlobalExpect
			item.LocalExpect = instance.Monitor.LocalExpect
		}
		var scope []string
		if object, ok := status.Cluster.Object[path]; ok {
			item.Orchestrate, item.Topology, scope = object.Orchestrate, object.Topology, object.Scope
		}
		if instance.Config != nil {
			if item.Orchestrate == "" {
				item.Orchestrate = instance.Config.Orchestrate
			}
			if item.Topology == "" {
				item.Topology = instance.Config.Topology
			}
			if len(scope) == 0 {
				scope = instance.Config.Scope
			}
		}
		var others []string
		item.ScopeTotal, others = scopeNodes(scope, nodeName)
		limit := min(len(others), maxNodeInstancePeers, budget)
		item.Peers, item.StartBlockersTruncated = nodeInstancePeers(status, path, others[:limit], &blockerBudget)
		list.StartBlockersTruncated = list.StartBlockersTruncated || item.StartBlockersTruncated
		item.PeersTruncated = limit < len(others)
		list.PeersTruncated = list.PeersTruncated || item.PeersTruncated
		budget -= limit
		list.Items = append(list.Items, item)
	}
	list.Count = len(list.Items)
	return list
}

// scopeNodes counts the distinct nodes of a scope, and returns those other
// than the node, sorted.
func scopeNodes(scope []string, nodeName string) (int, []string) {
	names := make(map[string]struct{}, len(scope))
	for _, name := range scope {
		if name != "" {
			names[name] = struct{}{}
		}
	}
	total := len(names)
	delete(names, nodeName)
	return total, sortedSetKeys(names)
}

// nodeInstancePeers gives, for other nodes of the scope of an object, the
// facts the daemon reads to start it there: whether the node reports and is
// frozen, its monitor state, and the instance it holds, its availability,
// provisioning, freeze, stop on purpose, monitor state and start blockers,
// those taken from budget. It says whether blockers were left out.
func nodeInstancePeers(status clusterStatusResponse, path string, names []string, budget *int) ([]NodeHeldInstancePeer, bool) {
	truncated := false
	peers := make([]NodeHeldInstancePeer, 0, len(names))
	for _, name := range names {
		peer := NodeHeldInstancePeer{Node: name}
		if node, reported := status.Cluster.Node[name]; reported {
			peer.Reported = true
			peer.NodeFrozenAt = setTimeOrEmpty(node.Status.FrozenAt)
			peer.NodeFrozenScope = node.Status.FrozenScope
			peer.NodeMonitorState = node.Monitor.State
			if instance, ok := node.Instance[path]; ok {
				if instance.Status != nil {
					peer.InstanceAvailability = instance.Status.Availability
					peer.InstanceProvisioned = instance.Status.Provisioned
					peer.InstanceFrozenAt = setTimeOrEmpty(instance.Status.FrozenAt)
					peer.InstanceFrozenScope = instance.Status.FrozenScope
					peer.InstanceStoppedAt = setTimeOrEmpty(instance.Status.StoppedAt)
					var left bool
					peer.InstanceStartBlockers, left = peerStartBlockers(instance.Status.Resources, budget)
					truncated = truncated || left
				}
				if instance.Monitor != nil {
					peer.InstanceMonitorState = instance.Monitor.State
				}
			}
		}
		peers = append(peers, peer)
	}
	return peers, truncated
}

// peerStartBlockers gives the start blockers of the resources of an
// instance, those no resync lifts first, which refuse a switch, then by
// resource id, at most maxPeerStartBlockers and what remains of budget,
// which it takes them from, their resource ids and reasons bounded. It says
// whether blockers were left out.
func peerStartBlockers(resources map[string]clusterResourceStatus, budget *int) ([]NodePeerStartBlocker, bool) {
	var rids []string
	for rid, resource := range resources {
		if resource.StartBlocker != nil {
			rids = append(rids, rid)
		}
	}
	if len(rids) == 0 {
		return nil, false
	}
	sort.Slice(rids, func(i, j int) bool {
		left, right := resources[rids[i]].StartBlocker.Resync, resources[rids[j]].StartBlocker.Resync
		if left != right {
			return !left
		}
		return rids[i] < rids[j]
	})
	limit := min(len(rids), maxPeerStartBlockers, *budget)
	blockers := make([]NodePeerStartBlocker, 0, limit)
	for _, rid := range rids[:limit] {
		blocker := resources[rid].StartBlocker
		blockers = append(blockers, NodePeerStartBlocker{
			RID:    boundJSONText(rid, maxPeerBlockerRIDBytes),
			Reason: boundJSONText(blocker.Reason, maxPeerBlockerReasonBytes),
			Resync: blocker.Resync,
		})
	}
	*budget -= limit
	if len(blockers) == 0 {
		blockers = nil
	}
	return blockers, limit < len(rids)
}

// boundJSONText keeps text whole when JSON encodes it in at most limit
// bytes, quotes left out, and otherwise cuts it where the kept part and an
// ending … fit: JSON writes <, >, & and U+2028 on six bytes, other runes on
// up to four, so a bound in code points would not bound the result.
func boundJSONText(text string, limit int) string {
	cost := func(r rune) int {
		switch {
		case r == '"' || r == '\\' || r == '\n' || r == '\r' || r == '\t':
			return 2
		case r < 0x20 || r == '<' || r == '>' || r == '&' || r == 0x2028 || r == 0x2029:
			return 6
		case r == utf8.RuneError:
			return 6
		default:
			return utf8.RuneLen(r)
		}
	}
	total := 0
	for _, r := range text {
		total += cost(r)
	}
	if total <= limit {
		return text
	}
	budget := limit - utf8.RuneLen('…')
	used := 0
	for index, r := range text {
		if used+cost(r) > budget {
			return text[:index] + "…"
		}
		used += cost(r)
	}
	return text
}

// setTimeOrEmptyOf is setTimeOrEmpty of a time a daemon may not publish:
// nil for none.
func setTimeOrEmptyOf(value *string) *string {
	if value == nil {
		return nil
	}
	set := setTimeOrEmpty(*value)
	return &set
}

// setTimeOrEmpty keeps a daemon time that is set, and gives an empty string
// for the zero time the daemon publishes when it is not.
func setTimeOrEmpty(value string) string {
	if !isSetTime(value) {
		return ""
	}
	return value
}

func nodeMembershipFacts(nodeName string, configuredNodes []string) NodeMembershipFacts {
	peers := make(map[string]struct{}, len(configuredNodes))
	isConfigured := false
	for _, name := range configuredNodes {
		if name == nodeName {
			isConfigured = true
			continue
		}
		peers[name] = struct{}{}
	}
	names := sortedSetKeys(peers)
	end := min(len(names), maxNodeStatusConfiguredPeers)
	items := append([]string{}, names[:end]...)
	return NodeMembershipFacts{
		IsConfigured: isConfigured,
		ConfiguredPeers: NodeNameList{
			Total: len(names), Count: len(items), Items: items, Truncated: end < len(names),
		},
	}
}

// localDaemonNodeAlias is the daemon alias of the node receiving the request.
const localDaemonNodeAlias = "_"

// errNodeTarget is the error of every tool given an invalid node.
// A question on the cluster names no node: the error names where the nodes
// are, rather than leaving the model to ask the user for one.
var errNodeTarget = errors.New("node must be one exact OpenSVC node name of at most 255 characters, without wildcard, selector or the _ alias: get_cluster_status lists the nodes of the cluster; for a question on the cluster, call this tool for each of them")

// unknownNodeTitle is the title of the problem the daemon answers, with a
// 404, for a node it has no status of: a name that is no node of the
// cluster, or a node whose daemon publishes nothing.
const unknownNodeTitle = "node status data not found"

// ExplainUnknownNode names, in the refusal of a node the daemon does not
// know, where the nodes are. On 2026-10-30, with no node named in the
// conversation, a model called list_daemon_orchestrations with a made-up
// node, read the 404 of the daemon, and asked the user for a node.
func ExplainUnknownNode(err error) error {
	var problem interface {
		HTTPStatus() int
		ProblemTitle() string
	}
	if errors.As(err, &problem) && problem.HTTPStatus() == http.StatusNotFound && strings.EqualFold(problem.ProblemTitle(), unknownNodeTitle) {
		return fmt.Errorf("%w: no node of this name reports to the cluster; get_cluster_status lists the nodes of the cluster", err)
	}
	return err
}

// validateNodeTarget requires one exact node name. The daemon resolves the _
// alias to itself, which is the node carrying the cluster VIP: it would move
// on failover, so a node diagnostic always names its node.
func validateNodeTarget(node string) error {
	if node == localDaemonNodeAlias || !validExactNodeName(node) {
		return errNodeTarget
	}
	return nil
}

func (s *Service) GetNodeLogs(ctx context.Context, options GetNodeLogsOptions) (NodeLogList, error) {
	node := options.Node
	if err := validateNodeTarget(node); err != nil {
		return NodeLogList{}, err
	}
	lines := options.Lines
	if lines == 0 {
		lines = defaultGetInstanceLogsLines
	}
	if lines < 1 || lines > maxGetInstanceLogsLines {
		return NodeLogList{}, fmt.Errorf("node log lines must be between 1 and %d", maxGetInstanceLogsLines)
	}
	component := strings.TrimSpace(options.Component)
	if len(component) > maxInstanceLogFieldRunes || strings.IndexFunc(component, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("_./:#-", r))
	}) >= 0 {
		return NodeLogList{}, fmt.Errorf("component must be one exact OpenSVC component of at most 255 characters")
	}
	ids, err := validateNodeLogIDs(options)
	if err != nil {
		return NodeLogList{}, err
	}
	object := ""
	if options.Path != "" {
		reference, err := validateExactObjectPath(options.Path)
		if err != nil {
			return NodeLogList{}, err
		}
		object = reference.Path
	}
	getter, ok := s.client.(SSEGetter)
	if !ok {
		return NodeLogList{}, fmt.Errorf("OpenSVC daemon client does not support SSE requests")
	}

	endpoint := fmt.Sprintf("/api/node/name/%s/log", node)
	query := url.Values{"follow": {"false"}, "lines": {strconv.Itoa(lines + 1)}}
	// The daemon reads each filter as a journal match: matches on distinct
	// fields must all hold.
	for _, match := range [][2]string{
		{"PKG", component}, {"EXEC_ID", ids.ExecID}, {"SESSION_ID", ids.SessionID}, {"ORCHESTRATION_ID", ids.OrchestrationID},
	} {
		if match[1] != "" {
			query.Add("filter", match[0]+"="+match[1])
		}
	}
	most, err := addMinLevel(query, options.MinLevel)
	if err != nil {
		return NodeLogList{}, err
	}
	if object != "" {
		query.Set("paths", object)
	}
	longest := maxLogWindow
	if !query.Has("filter") && !query.Has("paths") {
		longest = maxNodeLogWindow
	}
	times, err := options.LogWindow.times(time.Now(), longest)
	if err != nil {
		return NodeLogList{}, err
	}
	window := times.window()
	window.addTo(query)
	entries := make([]NodeLogEntry, 0, lines+1)
	err = getter.GetSSE(ctx, endpoint, query, func(event string, _ string, data []byte) error {
		if event != "" && event != "log" {
			return fmt.Errorf("unexpected node log SSE event %q", event)
		}
		entry, err := parseNodeLogEntry(data, node, component, ids, options.env)
		if err != nil {
			return err
		}
		if object != "" && entry.ObjectPath != object {
			return fmt.Errorf("node log returned unexpected object %q", entry.ObjectPath)
		}
		if err := checkLogPriority(options.MinLevel, most, entry.Priority); err != nil {
			return err
		}
		if err := times.check(node, data, entry.Timestamp); err != nil {
			return err
		}
		entries = append(entries, entry)
		if len(entries) > lines+1 {
			return fmt.Errorf("node log endpoint returned more than %d requested events", lines+1)
		}
		return nil
	})
	if err != nil {
		return NodeLogList{}, fmt.Errorf("get node logs: %w", err)
	}

	truncated := len(entries) > lines
	if truncated {
		entries = entries[len(entries)-lines:]
	}
	entries, bounded := boundNodeLogEntries(entries)
	truncated = truncated || bounded
	if entries == nil {
		entries = []NodeLogEntry{}
	}
	return NodeLogList{
		Provenance: s.newProvenance(), Node: node, Component: component, IDs: ids, Path: object, MinLevel: options.MinLevel, LogWindow: window,
		Lines: lines, Count: len(entries), Entries: entries, Truncated: truncated,
	}, nil
}

const (
	maxNodeLabels          = 100
	maxNodeLabelValueRunes = 1024
)

func nodeConfigFacts(config clusterNodeConfig) *NodeConfigFacts {
	names := make([]string, 0, len(config.Labels))
	for name := range config.Labels {
		names = append(names, name)
	}
	sort.Strings(names)
	labels := make(map[string]string, min(len(names), maxNodeLabels))
	truncated := len(names) > maxNodeLabels
	for _, name := range names[:min(len(names), maxNodeLabels)] {
		value, shortened := boundedRunes(config.Labels[name], maxNodeLabelValueRunes)
		label, labelShortened := boundedRunes(name, maxNodeLabelValueRunes)
		labels[label] = value
		truncated = truncated || shortened || labelShortened
	}
	env, _ := boundedRunes(config.Env, maxNodeLabelValueRunes)
	return &NodeConfigFacts{
		Env: env, Labels: labels, LabelsTruncated: truncated,
		MaintenanceGracePeriodNS: config.MaintenanceGracePeriod,
		RejoinGracePeriodNS:      config.RejoinGracePeriod,
		ReadyPeriodNS:            config.ReadyPeriod,
	}
}

// validateNodeLogIDs accepts empty ids or canonical UUIDs, lowered as the
// daemon logs them: a journal match is case sensitive.
func validateNodeLogIDs(options GetNodeLogsOptions) (NodeLogIDs, error) {
	var ids NodeLogIDs
	for _, field := range []struct {
		name   string
		value  string
		target *string
	}{
		{"exec_id", options.ExecID, &ids.ExecID},
		{"session_id", options.SessionID, &ids.SessionID},
		{"orchestration_id", options.OrchestrationID, &ids.OrchestrationID},
	} {
		if field.value == "" {
			continue
		}
		if !daemonExecutionUUIDPattern.MatchString(field.value) {
			return NodeLogIDs{}, fmt.Errorf("node log %s must be a canonical UUID", field.name)
		}
		*field.target = strings.ToLower(field.value)
	}
	return ids, nil
}

func parseNodeLogEntry(data []byte, expectedNode string, expectedComponent string, expectedIDs NodeLogIDs, env []string) (NodeLogEntry, error) {
	var envelope daemonNodeLogEnvelope
	leftOut, err := decodeJournalEntry(data, &envelope)
	if err != nil {
		return NodeLogEntry{}, fmt.Errorf("decode node log envelope: %w", err)
	}
	payload, err := envelope.daemonInstanceLogEnvelope.payload()
	if err != nil {
		return NodeLogEntry{}, fmt.Errorf("decode nested OpenSVC node log payload: %w", err)
	}
	if payload.Node != "" && payload.Node != expectedNode {
		return NodeLogEntry{}, fmt.Errorf("node log returned unexpected node %q", payload.Node)
	}
	if expectedComponent != "" && payload.Component != expectedComponent {
		return NodeLogEntry{}, fmt.Errorf("node log returned unexpected component %q", payload.Component)
	}
	for name, ids := range map[string][2]string{
		"execution":     {expectedIDs.ExecID, payload.ExecID},
		"session":       {expectedIDs.SessionID, payload.SessionID},
		"orchestration": {expectedIDs.OrchestrationID, payload.OrchestrationID},
	} {
		if ids[0] != "" && ids[1] != ids[0] {
			return NodeLogEntry{}, fmt.Errorf("node log returned unexpected %s id %q", name, boundInstanceLogField(ids[1]))
		}
	}
	message := normalizeInstanceLogText(maskEnvValues(maskGivenEnv(payload.Message, env)))
	leftOut = leftOut && message == ""
	if leftOut {
		message = logMessageLeftOut
	}
	if message == "" {
		return NodeLogEntry{}, fmt.Errorf("node log entry has no message")
	}
	return NodeLogEntry{
		Timestamp:        boundInstanceLogField(payload.Timestamp),
		Level:            strings.ToLower(boundInstanceLogField(payload.Level)),
		Priority:         boundInstanceLogField(envelope.Priority),
		Message:          message,
		MessageTruncated: leftOut,
		Component:        boundInstanceLogField(payload.Component),
		SystemdUnit:      boundInstanceLogField(envelope.SystemdUnit),
		ObjectPath:       boundInstanceLogField(payload.Object),
		ResourceID:       boundInstanceLogField(payload.ResourceID),
		SessionID:        boundInstanceLogField(payload.SessionID),
		ExecID:           boundInstanceLogField(payload.ExecID),
		EventID:          boundInstanceLogField(payload.EventID),
		RequestID:        boundInstanceLogField(payload.RequestID),
		OrchestrationID:  boundInstanceLogField(payload.OrchestrationID),
	}, nil
}

func boundNodeLogEntries(entries []NodeLogEntry) ([]NodeLogEntry, bool) {
	remaining := maxInstanceLogsTotalMessageRunes
	selected := make([]NodeLogEntry, 0, len(entries))
	truncated := false
	for index := len(entries) - 1; index >= 0; index-- {
		if remaining == 0 {
			truncated = true
			break
		}
		entry := entries[index]
		message, shortened, used := boundInstanceLogMessage(entry.Message, remaining)
		entry.Message = message
		entry.MessageTruncated = entry.MessageTruncated || shortened
		remaining -= used
		truncated = truncated || entry.MessageTruncated
		selected = append(selected, entry)
	}
	slices.Reverse(selected)
	return selected, truncated
}
