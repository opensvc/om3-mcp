package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/opensvc/om3-mcp/internal/core"
)

type ListNodeNetworkReservationsInput struct {
	Node    string `json:"node" jsonschema:"the exact name of the node; no wildcard, selector or the _ alias"`
	Network string `json:"network,omitempty" jsonschema:"optional exact name of a cluster backend network; omitted, every network"`
}

type NodeOnlyInput struct {
	Node string `json:"node" jsonschema:"the exact name of the node; no wildcard, selector or the _ alias"`
}

type GetNodeDRBDConfigInput struct {
	Node string `json:"node" jsonschema:"the exact name of the node; no wildcard, selector or the _ alias"`
	Name string `json:"name" jsonschema:"the DRBD resource name, the base name of its file /etc/drbd.d/<name>.res, without / or \\"`
}

type ListNodeNetworkReservationsOutput = core.NodeNetworkReservationList

type ListNodeLocksOutput = core.NodeLockList

type GetNodeDRBDConfigOutput = core.NodeDRBDConfig

type GetNodeStatusInput struct {
	Node      string `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
	Instances bool   `json:"instances,omitempty" jsonschema:"optional; true adds the instances of svc and vol objects the node holds, at most 200, with their status, monitor and frozen or stopped times, the orchestration, topology and scope size of their object, and for each other node of the scope the facts the daemon reads to start the object there"`
}

type GetNodeStatusOutput = core.NodeStatus

type GetNodeConfigInput struct {
	Node string `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
}

type GetNodeConfigOutput = core.NodeConfig

type GetNodeLogsInput struct {
	Node            string   `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard or selector"`
	Lines           int      `json:"lines,omitempty" jsonschema:"optional maximum number of recent log entries between 1 and 100; defaults to 50"`
	Component       string   `json:"component,omitempty" jsonschema:"optional exact OpenSVC component such as daemon/hbctrl; filters the journal PKG field"`
	ExecID          string   `json:"exec_id,omitempty" jsonschema:"optional canonical UUID of a daemon execution, as listed by list_daemon_executions; keeps the entries logged under it"`
	SessionID       string   `json:"session_id,omitempty" jsonschema:"optional canonical UUID of a session; keeps the entries logged under it on this node"`
	OrchestrationID string   `json:"orchestration_id,omitempty" jsonschema:"optional canonical UUID of an orchestration; keeps the entries logged under it on this node"`
	Path            string   `json:"path,omitempty" jsonschema:"optional exact OpenSVC object path; keeps the entries about it on this node, even of an object deleted since"`
	MinLevel        LogLevel `json:"min_level,omitempty" jsonschema:"optional level: error, or warn for the warnings and the errors; every entry by default"`
	Since           string   `json:"since,omitempty" jsonschema:"optional start of the window to read: a negative duration before now, as -30m, or a RFC 3339 time; lines are then the last ones of the window, of an hour at most, 24 hours with component, path, min_level or an id. An error with a node before v3.0.0-rc77 answering out of the window"`
	Until           string   `json:"until,omitempty" jsonschema:"optional end of the window to read, as since, which it requires; now by default"`
}

type GetNodeLogsOutput = core.NodeLogList

type ListNodeCapabilitiesInput struct {
	Node   string `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
	Limit  int    `json:"limit,omitempty" jsonschema:"optional page size between 1 and 200; defaults to 100"`
	Cursor string `json:"cursor,omitempty" jsonschema:"optional next_cursor returned by a previous call for the same node"`
}

type ListNodeCapabilitiesOutput = core.NodeCapabilityList

type ListNodeDriversInput struct {
	Node      string `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
	Limit     int    `json:"limit,omitempty" jsonschema:"optional page size between 1 and 200; defaults to 100"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"optional next_cursor returned by a previous call for the same node and filters"`
	Group     string `json:"group,omitempty" jsonschema:"optional exact driver group, such as fs, disk, ip, container, app, task or sync"`
	Feature   string `json:"feature,omitempty" jsonschema:"optional exact feature the drivers have, a word of the features vocabulary the result gives, such as provision, resize or snapshot"`
	Available *bool  `json:"available,omitempty" jsonschema:"optional: true keeps the drivers the node has what they need for, false those it has not"`
}

type ListNodeDriversOutput = core.NodeDriverList

type ListNodePropertiesInput struct {
	Node    string   `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
	Names   []string `json:"names,omitempty" jsonschema:"optional exact property names; combined with sources using AND; at most 32 entries"`
	Sources []string `json:"sources,omitempty" jsonschema:"optional exact collection sources such as probe config or default; combined with names using AND; at most 32 entries"`
	Limit   int      `json:"limit,omitempty" jsonschema:"optional page size between 1 and 200; defaults to 100"`
	Cursor  string   `json:"cursor,omitempty" jsonschema:"optional next_cursor returned by a previous call with the same node and filters"`
}

type ListNodePropertiesOutput = core.NodePropertyList

type ListNodeHardwareInput struct {
	Node    string   `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
	Types   []string `json:"types,omitempty" jsonschema:"optional exact hardware types such as pci or mem; combined with classes and drivers using AND; at most 32 entries"`
	Classes []string `json:"classes,omitempty" jsonschema:"optional exact hardware classes reported by OpenSVC; combined with types and drivers using AND; at most 32 entries"`
	Drivers []string `json:"drivers,omitempty" jsonschema:"optional exact driver names; an empty string selects entries with no reported driver; combined with types and classes using AND; at most 32 entries"`
	Limit   int      `json:"limit,omitempty" jsonschema:"optional page size between 1 and 200; defaults to 100"`
	Cursor  string   `json:"cursor,omitempty" jsonschema:"optional opaque next_cursor returned by a previous call with the same node and filters"`
}

type ListNodeHardwareOutput = core.NodeHardwareList

type ListNodePackagesInput struct {
	Node          string   `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
	Names         []string `json:"names,omitempty" jsonschema:"optional exact package names; combined with name_prefixes using OR and with types and architectures using AND; at most 32 entries"`
	NamePrefixes  []string `json:"name_prefixes,omitempty" jsonschema:"optional exact case-sensitive package name prefixes; combined with names using OR and with types and architectures using AND; at most 32 entries"`
	Types         []string `json:"types,omitempty" jsonschema:"optional exact package manager types such as deb rpm or snap; an empty string selects entries with no reported type; combined with name filters and architectures using AND; at most 32 entries"`
	Architectures []string `json:"architectures,omitempty" jsonschema:"optional exact package architectures such as amd64 or all; an empty string selects entries with no reported architecture; combined with name filters and types using AND; at most 32 entries"`
	Limit         int      `json:"limit,omitempty" jsonschema:"optional page size between 1 and 200; defaults to 100"`
	Cursor        string   `json:"cursor,omitempty" jsonschema:"optional opaque next_cursor returned by a previous call with the same node and filters"`
}

type ListNodePackagesOutput = core.NodePackageList

type ListNodeDisksInput struct {
	Node          string `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
	Type          string `json:"type,omitempty" jsonschema:"optional exact disk type such as mpath, disk or rom"`
	ClaimedOnly   bool   `json:"claimed_only,omitempty" jsonschema:"optional; true lists only the disks an OpenSVC object claims; exclusive with unclaimed_only"`
	UnclaimedOnly bool   `json:"unclaimed_only,omitempty" jsonschema:"optional; true lists only the disks no OpenSVC object claims; exclusive with claimed_only"`
	Limit         int    `json:"limit,omitempty" jsonschema:"optional page size between 1 and 200; defaults to 100"`
	Cursor        string `json:"cursor,omitempty" jsonschema:"optional opaque next_cursor returned by a previous call with the same node and filters"`
}

type ListNodeDisksOutput = core.NodeDiskList

type GetNodeSANTopologyInput struct {
	Node string `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
}

type GetNodeSANTopologyOutput = core.NodeSANTopology

type ListNodeIPAddressesInput struct {
	Node        string `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
	Interface   string `json:"interface,omitempty" jsonschema:"optional exact network interface name, such as eth0"`
	Family      string `json:"family,omitempty" jsonschema:"optional address family: ipv4 or ipv6"`
	UnicastOnly *bool  `json:"unicast_only,omitempty" jsonschema:"optional; defaults to true, leaving out multicast group memberships and link-local addresses; false lists every cached address"`
}

type ListNodeIPAddressesOutput = core.NodeIPAddressList

type GetNodeDaemonMetricsInput struct {
	Node     string   `json:"node" jsonschema:"required exact OpenSVC node name; no wildcard, selector or underscore alias"`
	Names    []string `json:"names,omitempty" jsonschema:"optional exact Prometheus metric family names; combined with prefixes using OR; at most 32 entries"`
	Prefixes []string `json:"prefixes,omitempty" jsonschema:"optional Prometheus metric family name prefixes; combined with names using OR; at most 32 entries"`
	Limit    int      `json:"limit,omitempty" jsonschema:"optional page size in metric families between 1 and 200; defaults to 100"`
	Cursor   string   `json:"cursor,omitempty" jsonschema:"optional next_cursor returned by a previous call with the same node and filters"`
}

type GetNodeDaemonMetricsOutput = core.NodeDaemonMetricList

type ProbeNodeReachabilityInput struct {
	Node string `json:"node" jsonschema:"required exact OpenSVC node name to probe through the daemon proxy path; no wildcard, selector or underscore alias"`
}

type ProbeNodeReachabilityOutput = core.NodeReachabilityProbe

func RegisterNodeTools(registrar *Registrar, service *core.Service) error {
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:        "get_node_config",
			Title:       "Get node configuration",
			Description: "Read the bounded raw OpenSVC node configuration file for one exact node; get_node_config_keywords reads it by keyword. The MCP always requests daemon-side secret redaction, gives the URLs the daemon keeps without their credentials, the url of a store without its user information, query and fragment, and every other URL, comments included, without its user information, returns at most 65536 bytes, and does not otherwise interpret the configuration. Requires root access to the daemon endpoint.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input GetNodeConfigInput) (*mcp.CallToolResult, GetNodeConfigOutput, error) {
			config, err := service.GetNodeConfig(ctx, input.Node)
			if err != nil {
				return nil, GetNodeConfigOutput{}, err
			}
			return nil, config, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "list_node_packages",
			Title: "List node packages",
			Description: "List bounded package entries from one OpenSVC node package cache, with exact-name, name-prefix, type, and architecture filters and stable pagination. " +
				"Preserves versions, installation timestamps, signatures, empty source fields, and duplicate entries without comparing versions or interpreting freshness, vulnerability, compatibility, or trust. " +
				"This root-only read does not inventory packages, execute push pkg, contact a collector, or refresh the cache; a missing cache remains an explicit daemon error: refresh_node_packages rebuilds it.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListNodePackagesInput) (*mcp.CallToolResult, ListNodePackagesOutput, error) {
			packages, err := service.ListNodePackages(ctx, core.ListNodePackagesOptions{
				Node: input.Node, Names: input.Names, NamePrefixes: input.NamePrefixes, Types: input.Types,
				Architectures: input.Architectures, Limit: input.Limit, Cursor: input.Cursor,
			})
			if err != nil {
				return nil, ListNodePackagesOutput{}, err
			}
			return nil, packages, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "list_node_hardware",
			Title: "List node hardware",
			Description: "List bounded hardware entries from one OpenSVC node system cache, with exact type, class, and driver filters and stable pagination. " +
				"Preserves paths, descriptions, empty drivers, and duplicate devices without interpreting availability or health. " +
				"This root-only read does not refresh the cache; a missing cache remains an explicit daemon error until asset data has been pushed: refresh_node_hardware rebuilds it.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListNodeHardwareInput) (*mcp.CallToolResult, ListNodeHardwareOutput, error) {
			hardware, err := service.ListNodeHardware(ctx, core.ListNodeHardwareOptions{
				Node: input.Node, Types: input.Types, Classes: input.Classes, Drivers: input.Drivers, Limit: input.Limit, Cursor: input.Cursor,
			})
			if err != nil {
				return nil, ListNodeHardwareOutput{}, err
			}
			return nil, hardware, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "list_node_properties",
			Title: "List node properties",
			Description: "List bounded typed properties from one OpenSVC node system cache, with exact name and source filters and stable pagination. " +
				"Preserves string, number, and boolean values plus per-property collection errors without interpreting health. " +
				"This root-only read does not refresh the cache; a missing cache remains an explicit daemon error until asset data has been pushed.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListNodePropertiesInput) (*mcp.CallToolResult, ListNodePropertiesOutput, error) {
			properties, err := service.ListNodeProperties(ctx, core.ListNodePropertiesOptions{
				Node: input.Node, Names: input.Names, Sources: input.Sources, Limit: input.Limit, Cursor: input.Cursor,
			})
			if err != nil {
				return nil, ListNodePropertiesOutput{}, err
			}
			return nil, properties, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "get_node_status",
			Title: "Get node status",
			Description: "Read the last-known OpenSVC status, membership context, monitor state, capacity statistics, overload thresholds, environment and labels matched by object node selectors, daemon grace periods, bounded heartbeat facts, and daemon process and subsystem states (listener, DNS, collector, scheduler, instance-monitor runner, daemon data) for one exact node; the DNS subsystem gives when the zones of the cluster were refreshed and complete, the address the daemon bound to serve them, and its bind error. Preserves exact stream, alert, peer, and timestamp values without an MCP health or freshness verdict. Uses the cluster status cache; it does not probe the node or refresh drivers. provenance.served_by names the node whose daemon answered, which may differ from the node described. " +
				"With instances, it adds the instances of svc and vol objects the node holds, a drain shutting down the svc ones only, and for each the other nodes of its scope with the facts the daemon reads to start the object there: whether the node reports and is frozen, and the availability, provisioning, freeze, stop on purpose, monitor state and start blockers of the instance it holds: only a switch_object reads the blockers, waiting there for those a resync lifts and refused the others at once; a drain, a giveback or an ha failover does not wait for them, the start failing on that node. All from the same cluster status, filtered by the namespaces the caller may read: before a drain or a reboot of the node, one call rather than one list_object_instances per object. It gives facts, no verdict.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input GetNodeStatusInput) (*mcp.CallToolResult, GetNodeStatusOutput, error) {
			status, err := service.ReadNodeStatus(ctx, input.Node, input.Instances)
			if err != nil {
				return nil, GetNodeStatusOutput{}, err
			}
			return nil, status, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "get_node_logs",
			Title: "Get node logs",
			Description: "Read bounded recent OpenSVC om journal entries on one exact node, optionally filtering by level, object, OpenSVC component and the daemon execution, session or orchestration id the entries were logged under. To find what failed, give min_level error with since. " +
				"Use exec_id with the node of an execution from list_daemon_executions to read why it failed; a session or an orchestration may span several nodes, each read separately. since and until read a window of time, as around a failure older than the last lines: an hour at most, 24 hours with a filter, moved back to read further. Includes the systemd unit when journald provides it. This finite read does not follow the stream, does not return systemd manager messages or workload stdout, and requires root; as of v3.0.0-rc54, a role on a namespace reads the entries of its objects only, out of the last lines of the node: fewer than lines, or none while they have some; path reads all of those of one object.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input GetNodeLogsInput) (*mcp.CallToolResult, GetNodeLogsOutput, error) {
			logs, err := service.GetNodeLogs(ctx, core.GetNodeLogsOptions{
				Node: input.Node, Lines: input.Lines, Component: input.Component,
				ExecID: input.ExecID, SessionID: input.SessionID, OrchestrationID: input.OrchestrationID,
				Path: input.Path, MinLevel: string(input.MinLevel),
				LogWindow: core.LogWindow{Since: input.Since, Until: input.Until},
			})
			if err != nil {
				return nil, GetNodeLogsOutput{}, err
			}
			return nil, logs, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "list_node_capabilities",
			Title: "List node capabilities",
			Description: "List the exact capability markers cached by OpenSVC for one node, with bounded pagination. " +
				"Capabilities can represent built-in support, environment detections, or driver sub-features; their presence does not prove configuration, use, reachability, or current health. " +
				"This root-only read does not trigger a capability scan or make changes: refresh_node_capabilities rescans them.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListNodeCapabilitiesInput) (*mcp.CallToolResult, ListNodeCapabilitiesOutput, error) {
			capabilities, err := service.ListNodeCapabilities(ctx, core.ListNodeCapabilitiesOptions{
				Node: input.Node, Limit: input.Limit, Cursor: input.Cursor,
			})
			if err != nil {
				return nil, ListNodeCapabilitiesOutput{}, err
			}
			return nil, capabilities, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "list_node_drivers",
			Title: "List node drivers",
			Description: "List the drivers of one OpenSVC node, the catalog its daemon describes: for each, what it does, its features, such as provision, resize or snapshot, with the vocabulary of their meanings, whether the node has what it needs, the grant using it needs and the one only its provision needs, the drivers a virtual one selects, and the driver an alias names. Filter by group, feature or availability, with bounded pagination. " +
				"Use it to choose the driver of a resource: the type keyword of a resource is the driver without its group, and an alias is kept for old configurations only. " +
				"It does not tell whether a driver is configured, used or healthy. This root-only read does not scan capabilities, execute drivers, or make changes.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListNodeDriversInput) (*mcp.CallToolResult, ListNodeDriversOutput, error) {
			drivers, err := service.ListNodeDrivers(ctx, core.ListNodeDriversOptions{
				Node: input.Node, Limit: input.Limit, Cursor: input.Cursor,
				Group: input.Group, Feature: input.Feature, Available: input.Available,
			})
			if err != nil {
				return nil, ListNodeDriversOutput{}, err
			}
			return nil, drivers, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "get_node_daemon_metrics",
			Title: "Get node daemon metrics",
			Description: "Read bounded Prometheus metric families exposed by the OpenSVC daemon of one exact node, with optional exact-name or prefix filters and family pagination. " +
				"Returns typed counters, gauges, summaries, histograms, labels, and values as source facts for advanced activity or performance diagnosis. " +
				"It does not interpret health, calculate rates, expose workload metrics, or modify daemon state.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input GetNodeDaemonMetricsInput) (*mcp.CallToolResult, GetNodeDaemonMetricsOutput, error) {
			metrics, err := service.GetNodeDaemonMetrics(ctx, core.GetNodeDaemonMetricsOptions{
				Node: input.Node, Names: input.Names, Prefixes: input.Prefixes, Limit: input.Limit, Cursor: input.Cursor,
			})
			if err != nil {
				return nil, GetNodeDaemonMetricsOutput{}, err
			}
			return nil, metrics, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "probe_node_reachability",
			Title: "Probe node reachability",
			Description: "Actively verify that one exact OpenSVC daemon answers through the contacted daemon's node proxy path. " +
				"A successful result means the target returned HTTP 204 and includes the end-to-end round-trip duration; it does not prove cluster, heartbeat, subsystem, object, or resource health. " +
				"The node is required because a default local probe would add little diagnostic evidence. Requires root access to the daemon endpoint.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ProbeNodeReachabilityInput) (*mcp.CallToolResult, ProbeNodeReachabilityOutput, error) {
			probe, err := service.ProbeNodeReachability(ctx, input.Node)
			if err != nil {
				return nil, ProbeNodeReachabilityOutput{}, err
			}
			return nil, probe, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "list_node_disks",
			Title: "List node disks",
			Description: "List the disks of one OpenSVC node from its disk inventory cache: identifier, device path, size, vendor, model, type, and the OpenSVC objects claiming disk regions. " +
				"Compare nodes to find a LUN missing on one of them. " +
				"The inventory holds presence and claims, not path or health states. " +
				"This root-only read does not refresh the cache, written by the push disks schedule; a missing cache remains an explicit daemon error: refresh_node_disks rebuilds it, and after scan_node_scsi shows a new LUN.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListNodeDisksInput) (*mcp.CallToolResult, ListNodeDisksOutput, error) {
			disks, err := service.ListNodeDisks(ctx, core.ListNodeDisksOptions{
				Node: input.Node, Type: input.Type, ClaimedOnly: input.ClaimedOnly, UnclaimedOnly: input.UnclaimedOnly,
				Limit: input.Limit, Cursor: input.Cursor,
			})
			if err != nil {
				return nil, ListNodeDisksOutput{}, err
			}
			return nil, disks, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "get_node_san_topology",
			Title: "Get node SAN topology",
			Description: "Read the SAN topology of one OpenSVC node from its system inventory cache: the initiators, such as iSCSI initiators or HBA ports, the initiator to target pairs, and the number of targets each initiator reaches. " +
				"The inventory holds the topology, not the state of the paths: a degraded multipath is not reported, a lost target is. " +
				"This root-only read does not refresh the cache, written by the push asset schedule; a missing cache remains an explicit daemon error.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input GetNodeSANTopologyInput) (*mcp.CallToolResult, GetNodeSANTopologyOutput, error) {
			topology, err := service.GetNodeSANTopology(ctx, core.GetNodeSANTopologyOptions{Node: input.Node})
			if err != nil {
				return nil, GetNodeSANTopologyOutput{}, err
			}
			return nil, topology, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "list_node_ip_addresses",
			Title: "List node IP addresses",
			Description: "List the addresses held by the network interfaces of one OpenSVC node, from the system cache the node writes on its push asset schedule: interface, address, prefix length, family, MAC and deprecated flag. " +
				"This is a snapshot of undated age, not the live state: use list_cluster_ip_resources for where an OpenSVC address is up now. " +
				"Multicast group memberships and link-local addresses are left out unless unicast_only is false. " +
				"This root-only read does not refresh the cache; a missing cache remains an explicit daemon error until asset data has been pushed.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListNodeIPAddressesInput) (*mcp.CallToolResult, ListNodeIPAddressesOutput, error) {
			unicastOnly := input.UnicastOnly == nil || *input.UnicastOnly
			addresses, err := service.ListNodeIPAddresses(ctx, core.ListNodeIPAddressesOptions{
				Node: input.Node, Interface: input.Interface, Family: input.Family, UnicastOnly: unicastOnly,
			})
			if err != nil {
				return nil, ListNodeIPAddressesOutput{}, err
			}
			return nil, addresses, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "list_node_network_reservations",
			Title: "List node network reservations",
			Description: "List the addresses one OpenSVC node holds reserved on the cluster backend networks, the daemon relaying the read to the node: network, ip, and the object and resource the address is reserved for. " +
				"They are read from the reservation store: an address shows as soon as it is drawn, before the status of its object does, which list_network_ips does not see. A node in maintenance or starting answers 503, one without heartbeat 404. Requires root.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListNodeNetworkReservationsInput) (*mcp.CallToolResult, ListNodeNetworkReservationsOutput, error) {
			result, err := service.ListNodeNetworkReservations(ctx, input.Node, input.Network)
			if err != nil {
				return nil, ListNodeNetworkReservationsOutput{}, err
			}
			return nil, result, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "list_node_locks",
			Title: "List node locks",
			Description: "List the cluster locks one OpenSVC node knows, the daemon relaying the read to the node: what its clients hold, and what it granted while it spoke for the cluster, which its clients may not have heard yet. " +
				"A node taking the speaking over rebuilds its lock table from these: use it when list_cluster_locks, the table of the node speaking, fails, such as with a 503 while the speaking moves. Takes and releases nothing. Requires root.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input NodeOnlyInput) (*mcp.CallToolResult, ListNodeLocksOutput, error) {
			result, err := service.ListNodeLocks(ctx, input.Node)
			if err != nil {
				return nil, ListNodeLocksOutput{}, err
			}
			return nil, result, nil
		},
	); err != nil {
		return err
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "get_node_drbd_config",
			Title: "Get node DRBD config",
			Description: "Read the file of one DRBD resource on one OpenSVC node, /etc/drbd.d/<name>.res, the daemon relaying the read to the node: the disks, addresses and options of each node of the resource. A file missing answers 404. " +
				"The files om3 writes hold no shared-secret; a value of one written by hand is masked, secrets_masked counts it. Text at most 64 KiB. Requires root.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input GetNodeDRBDConfigInput) (*mcp.CallToolResult, GetNodeDRBDConfigOutput, error) {
			result, err := service.GetNodeDRBDConfig(ctx, input.Node, input.Name)
			if err != nil {
				return nil, GetNodeDRBDConfigOutput{}, err
			}
			return nil, result, nil
		},
	); err != nil {
		return err
	}
	return nil
}
