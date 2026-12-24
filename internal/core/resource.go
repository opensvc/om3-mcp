package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sort"
	"strings"
)

const (
	defaultListObjectResourcesLimit = 100
	maxListObjectResourcesLimit     = 200
	maxResourceLogEntries           = 20
	// The bounds of what a resource holds and uses, as get_instance_status
	// sets them.
	maxResourceHoldClasses = 20
	maxResourceHoldValues  = 100
	maxResourceHoldRunes   = 1024
	maxResourceUses        = 200
)

type ListObjectResourcesOptions struct {
	Path   string
	Node   string
	RID    string
	Limit  int
	Cursor string
}

type ObjectResourceList struct {
	Provenance Provenance             `json:"provenance" jsonschema:"API source and MCP collection time of this result"`
	Object     ClusterObjectReference `json:"object" jsonschema:"the canonical OpenSVC object reference"`
	NodeFilter string                 `json:"node_filter,omitempty" jsonschema:"the optional node filter used for the daemon request"`
	RIDFilter  string                 `json:"rid_filter,omitempty" jsonschema:"the optional resource id filter used for the daemon request"`
	Total      int                    `json:"total" jsonschema:"the current number of visible resources matching the filters"`
	Count      int                    `json:"count" jsonschema:"the number of resources returned in this page"`
	Resources  []ObjectResourceStatus `json:"resources" jsonschema:"the resource status records sorted by node, encapsulated node, and resource id"`
	NextCursor string                 `json:"next_cursor,omitempty" jsonschema:"the opaque cursor to pass to retrieve the next page"`
	Truncated  bool                   `json:"truncated" jsonschema:"whether more matching resources remain after this page"`
}

type ObjectResourceStatus struct {
	Node             string                `json:"node" jsonschema:"the instance node name"`
	EncapNode        string                `json:"encap_node,omitempty" jsonschema:"the encapsulated node name when the resource status comes from an encapsulated instance"`
	RID              string                `json:"rid" jsonschema:"the OpenSVC resource identifier"`
	Type             string                `json:"type" jsonschema:"the OpenSVC resource driver type"`
	Label            string                `json:"label" jsonschema:"the resource label reported by OpenSVC"`
	Status           string                `json:"status" jsonschema:"the resource availability status reported by OpenSVC"`
	Provisioned      string                `json:"provisioned" jsonschema:"the resource provisioned state reported by OpenSVC"`
	ProvisionedAt    string                `json:"provisioned_at,omitempty" jsonschema:"the timestamp associated with the resource provisioned state"`
	ConfigFlags      *ResourceConfigFlags  `json:"config_flags" jsonschema:"resource flags from the daemon config section, or null when that section is absent"`
	StatusFlags      *ResourceStatusFlags  `json:"status_flags" jsonschema:"resource flags from the daemon status section, or null when that section is absent"`
	Subset           string                `json:"subset,omitempty" jsonschema:"the resource subset name"`
	Tags             []string              `json:"tags" jsonschema:"the resource tags reported by OpenSVC"`
	RestartRemaining int                   `json:"restart_remaining" jsonschema:"the remaining automatic restart attempts"`
	RestartLastAt    string                `json:"restart_last_at,omitempty" jsonschema:"the timestamp of the last automatic restart attempt"`
	Logs             []ResourceLogEntry    `json:"logs" jsonschema:"the bounded resource status messages reported by OpenSVC"`
	LogsTruncated    bool                  `json:"logs_truncated" jsonschema:"whether additional resource status messages were omitted"`
	StartBlocker     *ResourceStartBlocker `json:"start_blocker,omitempty" jsonschema:"what would refuse a start of the resource on this node now; absent when nothing would, or with a daemon that does not report it"`
	ConfigError      string                `json:"config_error,omitempty" jsonschema:"the configuration error the undef status of the resource is due to, its start refusing that configuration; absent when there is none, or with a daemon that does not report it"`
	RPOBreachedAt    string                `json:"rpo_breached_at,omitempty" jsonschema:"when the copy this resource keeps on the node breaches, or breached, its recovery point objective: past it, this node taking over would lose more data than allowed; absent when it keeps none, and from daemons before v3.0.0-rc42"`
	// ConfiguredHolds and Holds are what the resource holds, as configured
	// and as found running, bounded as get_instance_status bounds them.
	ConfiguredHolds map[string][]string `json:"configured_holds,omitzero" jsonschema:"bounded values the resource holds on the node publishing the configuration, or on every node when shared, as configured, by class code: mnt a mount point, bdev a block device, vg, lv, zpool, zfs, md, file, dm, drbd, rbd, diskid, ctr a container name, ip, export, vol a volume used alone, svol a volume shared, which two objects may both hold, a class of a newer daemon said as it is, values sorted: a configuration of another object holding one of them on the same node is refused; none for a disabled resource; absent when none, and from daemons before v3.0.0-rc54"`
	Holds           map[string][]string `json:"holds,omitzero" jsonschema:"bounded block devices the resource holds on the node while up or stdby up, the ones it exposes and the ones it is made on, each by its named and its resolved path, class bdev: they complete the holds of the configuration, a mount point or an address being there only; absent when none, when the resource is down, and from daemons before v3.0.0-rc54"`
	Uses            []string            `json:"uses,omitzero" jsonschema:"bounded objects the resource uses, as the node evaluates the configuration, sorted: the datastores it reads, a datastore named by a pattern being the pattern, the vol object of a volume, and with later daemons the store of a sync, registry, network and array objects; none for a disabled resource; absent when none, and from daemons before v3.0.0-rc70"`
	HoldsTruncated  bool                `json:"holds_truncated,omitempty" jsonschema:"whether values of configured_holds or holds were left out, after 20 classes or 100 values of a class, or a value shortened past 1024 code points; get_instance_status bounds them the same"`
	UsesTruncated   bool                `json:"uses_truncated,omitempty" jsonschema:"whether objects of uses were left out after 200"`
}

// ResourceStartBlocker is what would refuse a start of a resource on its node
// now, as a replicated disk not up to date. A switch waits for the blockers
// of its destination a resync lifts, another node holding the data up to
// date, before it stops the source; it is refused a destination with a
// blocker no resync lifts, or one no other node holds up to date.
type ResourceStartBlocker struct {
	Reason string `json:"reason" jsonschema:"what blocks the start, as the daemon says it, such as drbd r0 disk Outdated"`
	Resync bool   `json:"resync" jsonschema:"whether a resync from another node holding the data up to date lifts it, which a standby start of the object of path, else of this object, starts; with no other node holding it up to date, a switch to this node is refused even when true"`
	Path   string `json:"path,omitempty" jsonschema:"the object holding the blocked resource, as the volume of a volume resource, whatever resync says; absent when it is this object. Its standby start starts the resync only when resync is true"`
}

type ResourceConfigFlags struct {
	IsDisabled  bool `json:"is_disabled" jsonschema:"the exact disabled flag reported in the resource config section"`
	IsMonitored bool `json:"is_monitored" jsonschema:"the exact monitored flag reported in the resource config section"`
	IsStandby   bool `json:"is_standby" jsonschema:"the exact standby flag reported in the resource config section"`
	IsShared    bool `json:"is_shared,omitempty" jsonschema:"true when the resource is shared and holds something: what it holds is reachable from every node, and held on every one. Absent says nothing: a shared resource disabled, or holding nothing as configured, does not publish it, nor daemons before v3.0.0-rc54"`
}

type ResourceStatusFlags struct {
	Disable  bool `json:"disable" jsonschema:"the exact disable flag reported in the resource status section"`
	Monitor  bool `json:"monitor" jsonschema:"the exact monitor flag reported in the resource status section"`
	Optional bool `json:"optional" jsonschema:"the exact optional flag reported in the resource status section"`
	Standby  bool `json:"standby" jsonschema:"the exact standby flag reported in the resource status section"`
	Encap    bool `json:"encap" jsonschema:"the exact encapsulation flag reported in the resource status section"`
	Stopped  bool `json:"stopped,omitempty" jsonschema:"true when the resource was stopped on purpose: the daemon does not start it again on its own; absent when false"`
	// DependsOnPeers is left out when false, as the daemon does.
	DependsOnPeers bool `json:"depends_on_peers,omitempty" jsonschema:"true when the status reads a state the actions of the peer instances change, as a scsi reservation or the roles of a replicated device: the daemon evaluates it again when a peer instance status changes; absent when false, and from daemons before v3.0.0-rc42"`
}

type ResourceLogEntry struct {
	Level   string `json:"level" jsonschema:"the resource status message level"`
	Message string `json:"message" jsonschema:"the resource status message"`
}

type daemonResourceConfig struct {
	IsDisabled  bool                `json:"is_disabled"`
	IsMonitored bool                `json:"is_monitored"`
	IsStandby   bool                `json:"is_standby"`
	IsShared    bool                `json:"is_shared"`
	Holds       map[string][]string `json:"holds"`
	Uses        []string            `json:"uses"`
}

func (c *daemonResourceConfig) UnmarshalJSON(data []byte) error {
	data, err := withPluralKeys(data, "holds")
	if err != nil {
		return err
	}
	type plain daemonResourceConfig
	return json.Unmarshal(data, (*plain)(c))
}

type daemonResourceStatus struct {
	Type        string         `json:"type"`
	Label       string         `json:"label"`
	Status      string         `json:"status"`
	Disable     bool           `json:"disable"`
	Monitor     bool           `json:"monitor"`
	Optional    bool           `json:"optional"`
	Standby     bool           `json:"standby"`
	Encap       bool           `json:"encap"`
	Stopped     bool           `json:"stopped"`
	Subset      string         `json:"subset"`
	Tags        []string       `json:"tags"`
	Info        IPResourceInfo `json:"info"`
	Provisioned struct {
		State string `json:"state"`
		Mtime string `json:"mtime"`
	} `json:"provisioned"`
	Log            []ResourceLogEntry    `json:"log"`
	StartBlocker   *ResourceStartBlocker `json:"start_blocker"`
	ConfigError    string                `json:"config_error"`
	Holds          map[string][]string   `json:"holds"`
	DependsOnPeers bool                  `json:"depends_on_peers"`
	RPOBreachedAt  string                `json:"rpo_breached_at"`
}

func (s *daemonResourceStatus) UnmarshalJSON(data []byte) error {
	data, err := withPluralKeys(data, "holds")
	if err != nil {
		return err
	}
	type plain daemonResourceStatus
	return json.Unmarshal(data, (*plain)(s))
}

type daemonResourceList struct {
	Items []struct {
		Meta struct {
			Node      string `json:"node"`
			Object    string `json:"object"`
			RID       string `json:"rid"`
			EncapNode string `json:"encap_node"`
		} `json:"meta"`
		Data struct {
			Config  *daemonResourceConfig `json:"config"`
			Monitor *struct {
				Restart *struct {
					Remaining int    `json:"remaining"`
					LastAt    string `json:"last_at"`
				} `json:"restart"`
			} `json:"monitor"`
			Status *daemonResourceStatus `json:"status"`
		} `json:"data"`
	} `json:"items"`
}

func (s *Service) ListObjectResources(ctx context.Context, options ListObjectResourcesOptions) (ObjectResourceList, error) {
	reference, err := validateExactObjectPath(options.Path)
	if err != nil {
		return ObjectResourceList{}, err
	}
	if len(options.Node) > 255 {
		return ObjectResourceList{}, fmt.Errorf("node filter exceeds 255 characters")
	}
	if len(options.RID) > 255 {
		return ObjectResourceList{}, fmt.Errorf("resource id filter exceeds 255 characters")
	}
	limit := options.Limit
	if limit == 0 {
		limit = defaultListObjectResourcesLimit
	}
	if limit < 1 || limit > maxListObjectResourcesLimit {
		return ObjectResourceList{}, fmt.Errorf("resource list limit must be between 1 and %d", maxListObjectResourcesLimit)
	}
	cursorKey, err := decodeResourceCursor(options.Cursor)
	if err != nil {
		return ObjectResourceList{}, err
	}

	query := url.Values{"path": {reference.Path}}
	if node := strings.TrimSpace(options.Node); node != "" {
		query.Set("node", node)
	}
	if rid := strings.TrimSpace(options.RID); rid != "" {
		query.Set("resource", rid)
	}
	var response daemonResourceList
	if err := s.client.GetJSON(ctx, "/api/resource", query, &response); err != nil {
		return ObjectResourceList{}, fmt.Errorf("list object resources: %w", err)
	}

	resources := make([]ObjectResourceStatus, 0, len(response.Items))
	for _, item := range response.Items {
		if item.Meta.Object != reference.Path {
			continue
		}
		resource := ObjectResourceStatus{
			Node:      item.Meta.Node,
			EncapNode: item.Meta.EncapNode,
			RID:       item.Meta.RID,
			Tags:      []string{},
			Logs:      []ResourceLogEntry{},
		}
		if item.Data.Config != nil {
			resource.ConfigFlags = &ResourceConfigFlags{
				IsDisabled: item.Data.Config.IsDisabled, IsMonitored: item.Data.Config.IsMonitored, IsStandby: item.Data.Config.IsStandby,
				IsShared: item.Data.Config.IsShared,
			}
			var truncated bool
			resource.ConfiguredHolds, truncated = boundedHolds(item.Data.Config.Holds)
			resource.HoldsTruncated = resource.HoldsTruncated || truncated
			if len(item.Data.Config.Uses) > 0 {
				uses := slices.Sorted(slices.Values(item.Data.Config.Uses))
				resource.UsesTruncated = len(uses) > maxResourceUses
				resource.Uses = uses[:min(len(uses), maxResourceUses)]
			}
		}
		if item.Data.Monitor != nil && item.Data.Monitor.Restart != nil {
			resource.RestartRemaining = item.Data.Monitor.Restart.Remaining
			resource.RestartLastAt = item.Data.Monitor.Restart.LastAt
		}
		if item.Data.Status != nil {
			resource.Type = item.Data.Status.Type
			resource.Label = item.Data.Status.Label
			resource.Status = item.Data.Status.Status
			resource.Provisioned = item.Data.Status.Provisioned.State
			resource.ProvisionedAt = item.Data.Status.Provisioned.Mtime
			resource.StatusFlags = &ResourceStatusFlags{
				Disable: item.Data.Status.Disable, Monitor: item.Data.Status.Monitor, Optional: item.Data.Status.Optional,
				Standby: item.Data.Status.Standby, Encap: item.Data.Status.Encap,
				Stopped:        item.Data.Status.Stopped,
				DependsOnPeers: item.Data.Status.DependsOnPeers,
			}
			var truncated bool
			resource.Holds, truncated = boundedHolds(item.Data.Status.Holds)
			resource.HoldsTruncated = resource.HoldsTruncated || truncated
			resource.Subset = item.Data.Status.Subset
			resource.Tags = append([]string{}, item.Data.Status.Tags...)
			logs := item.Data.Status.Log
			if len(logs) > maxResourceLogEntries {
				resource.LogsTruncated = true
				logs = logs[:maxResourceLogEntries]
			}
			resource.Logs = append([]ResourceLogEntry{}, logs...)
			resource.StartBlocker = item.Data.Status.StartBlocker
			resource.ConfigError = item.Data.Status.ConfigError
			resource.RPOBreachedAt = setTimeOrEmpty(item.Data.Status.RPOBreachedAt)
		}
		sort.Strings(resource.Tags)
		resources = append(resources, resource)
	}
	sort.Slice(resources, func(i, j int) bool { return resourceSortKey(resources[i]) < resourceSortKey(resources[j]) })
	start := sort.Search(len(resources), func(i int) bool { return resourceSortKey(resources[i]) > cursorKey })
	end := min(start+limit, len(resources))
	page := append([]ObjectResourceStatus{}, resources[start:end]...)
	result := ObjectResourceList{
		Object:     reference,
		NodeFilter: strings.TrimSpace(options.Node),
		RIDFilter:  strings.TrimSpace(options.RID),
		Total:      len(resources),
		Count:      len(page),
		Resources:  page,
		Truncated:  end < len(resources),
	}
	if result.Truncated {
		result.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(resourceSortKey(page[len(page)-1])))
	}
	result.Provenance = s.newProvenance()
	return result, nil
}

// boundedHolds copies the values a resource holds by class code, as
// get_instance_status bounds them: the first maxResourceHoldClasses classes
// by code, the first maxResourceHoldValues values of each, sorted, a value
// shortened past maxResourceHoldRunes code points; nil for none. It says
// whether anything was left out or shortened.
func boundedHolds(holds map[string][]string) (map[string][]string, bool) {
	if len(holds) == 0 {
		return nil, false
	}
	classes := slices.Sorted(maps.Keys(holds))
	truncated := len(classes) > maxResourceHoldClasses
	bounded := make(map[string][]string, min(len(classes), maxResourceHoldClasses))
	for _, class := range classes[:min(len(classes), maxResourceHoldClasses)] {
		values := slices.Sorted(slices.Values(holds[class]))
		if len(values) > maxResourceHoldValues {
			truncated = true
			values = values[:maxResourceHoldValues]
		}
		for index, value := range values {
			if runes := []rune(value); len(runes) > maxResourceHoldRunes {
				truncated = true
				values[index] = string(runes[:maxResourceHoldRunes-1]) + "…"
			}
		}
		bounded[class] = values
	}
	return bounded, truncated
}

func resourceSortKey(resource ObjectResourceStatus) string {
	return resource.Node + "\x00" + resource.EncapNode + "\x00" + resource.RID
}

func decodeResourceCursor(cursor string) (string, error) {
	if cursor == "" {
		return "", nil
	}
	if len(cursor) > 1024 {
		return "", fmt.Errorf("resource cursor exceeds 1024 characters")
	}
	value, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return "", fmt.Errorf("invalid resource cursor")
	}
	return string(value), nil
}
