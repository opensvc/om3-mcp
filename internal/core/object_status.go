package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
)

type ObjectStatus struct {
	Provenance       Provenance             `json:"provenance" jsonschema:"API source and MCP collection time of this result"`
	Object           ClusterObjectReference `json:"object" jsonschema:"the canonical OpenSVC object reference"`
	Availability     string                 `json:"availability,omitempty" jsonschema:"the aggregate object availability reported by OpenSVC"`
	Overall          string                 `json:"overall,omitempty" jsonschema:"the aggregate object overall status reported by OpenSVC"`
	Provisioned      string                 `json:"provisioned,omitempty" jsonschema:"the aggregate object provisioned state reported by OpenSVC"`
	Frozen           string                 `json:"frozen,omitempty" jsonschema:"the aggregate object freeze state reported by OpenSVC"`
	PlacementState   string                 `json:"placement_state,omitempty" jsonschema:"the aggregate object placement state reported by OpenSVC"`
	PlacementPolicy  string                 `json:"placement_policy,omitempty" jsonschema:"the configured object placement policy"`
	Orchestrate      string                 `json:"orchestrate,omitempty" jsonschema:"the configured object orchestration mode"`
	Topology         string                 `json:"topology,omitempty" jsonschema:"the configured object topology"`
	Priority         int                    `json:"priority" jsonschema:"the object orchestration priority, a smaller one served first; as of v3.0.3, the actions of an object of a negative one run at once, whatever node.max_parallel says"`
	Scope            []string               `json:"scope" jsonschema:"the sorted node names in the object scope"`
	UpdatedAt        string                 `json:"updated_at" jsonschema:"the last object status update timestamp reported by OpenSVC; use it to assess freshness"`
	UpInstancesCount int                    `json:"up_instances_count" jsonschema:"the aggregate number of up instances reported by OpenSVC"`
	InstanceCount    int                    `json:"instance_count" jsonschema:"the number of instances included in the object status"`
	InstanceNodes    []string               `json:"instance_nodes" jsonschema:"the sorted node names with an object instance"`
	// Instances saves the read of list_object_instances that followed most
	// reads of an object, only to tell where it runs.
	Instances          []ObjectStatusInstance `json:"instances" jsonschema:"the state of the instance on each node, sorted by node, at most 64: where the object runs; list_object_instances adds the issues, the targets and the resource counts"`
	InstancesTruncated bool                   `json:"instances_truncated,omitempty" jsonschema:"whether instances were left out past 64"`
	UnreportedNodes    []string               `json:"unreported_nodes,omitempty" jsonschema:"the nodes of the scope whose instance the daemon answering does not know: the availability and the counts leave it out, and it may be up there. The node is down, or its data is ignored, data_ignored in get_node_status, as during an upgrade; absent when every instance is known"`
	Flex               *InstanceFlexConfig    `json:"flex,omitempty" jsonschema:"for a flex object, the instances it wants up: target, between min and max; to read beside up_instances_count; absent for the other topologies"`
	Volume             *ObjectVolume          `json:"volume,omitempty" jsonschema:"for a vol, the pool that served it, its size and what it holds; absent for the other kinds, and when the daemon gives none of them"`
	// Datastore, Registry and Store are what the configuration of an
	// object holding keys says of it, from daemons of v3.0.0-rc74 on, as
	// the node that last published the configuration read it.
	Datastore *ObjectDatastore `json:"datastore,omitempty" jsonschema:"for an object holding keys, a cfg, sec, usr, registry or store, and with later daemons an array: its keys counted, their size and the namespaces it is shared with, never their names nor values; absent for the other kinds, and when the node that last published the configuration runs a daemon of before v3.0.0-rc74"`
	Registry  *ObjectRegistry  `json:"registry,omitempty" jsonschema:"for a registry: the server its pulls log in to, and as whom; absent for the other kinds, and when the node that last published the configuration runs a daemon of before v3.0.0-rc74"`
	Store     *ObjectStore     `json:"store,omitempty" jsonschema:"for a store: the tool keeping the backups, and where, credentials left out; absent for the other kinds, and when the node that last published the configuration runs a daemon of before v3.0.0-rc74"`
}

// ObjectStatusInstance is the state of an object on one node, as the object
// status holds it.
type ObjectStatusInstance struct {
	Node          string `json:"node" jsonschema:"the node of the instance"`
	Availability  string `json:"availability,omitempty" jsonschema:"the instance availability reported by OpenSVC; absent when the node publishes no status"`
	Overall       string `json:"overall,omitempty" jsonschema:"the instance overall status reported by OpenSVC"`
	Provisioned   string `json:"provisioned,omitempty" jsonschema:"the instance provisioned state reported by OpenSVC"`
	MonitorState  string `json:"monitor_state,omitempty" jsonschema:"the instance monitor state, as idle, or start failed"`
	FrozenAt      string `json:"frozen_at,omitempty" jsonschema:"when the instance was frozen; absent when it is not"`
	StoppedAt     string `json:"stopped_at,omitempty" jsonschema:"when the instance was stopped on purpose; absent when it was not, and from daemons before v3.0.0-rc40"`
	LastStartedAt string `json:"last_started_at,omitempty" jsonschema:"when the instance last started; absent when the node knows of no start"`
	UpdatedAt     string `json:"updated_at,omitempty" jsonschema:"the last instance status update reported by OpenSVC; use it to assess freshness"`
}

const maxObjectStatusInstances = 64

// objectStatusInstances projects the instances of an object on nodes, sorted.
func objectStatusInstances(instances map[string]daemonInstance, nodes []string) []ObjectStatusInstance {
	projected := make([]ObjectStatusInstance, 0, min(len(nodes), maxObjectStatusInstances))
	for _, node := range nodes[:min(len(nodes), maxObjectStatusInstances)] {
		raw := instances[node]
		instance := ObjectStatusInstance{Node: node}
		if raw.Status != nil {
			instance.Availability = raw.Status.Availability
			instance.Overall = raw.Status.Overall
			instance.Provisioned = raw.Status.Provisioned
			instance.FrozenAt = setTimeOrEmpty(raw.Status.FrozenAt)
			instance.StoppedAt = setTimeOrEmpty(raw.Status.StoppedAt)
			instance.LastStartedAt = setTimeOrEmpty(raw.Status.LastStartedAt)
			instance.UpdatedAt = setTimeOrEmpty(raw.Status.UpdatedAt)
		}
		if raw.Monitor != nil {
			instance.MonitorState = raw.Monitor.State
		}
		projected = append(projected, instance)
	}
	return projected
}

// ObjectVolume is the storage of a vol object.
type ObjectVolume struct {
	Pool      string `json:"pool" jsonschema:"the pool that served the volume, empty when the daemon names none"`
	SizeBytes int64  `json:"size_bytes" jsonschema:"the size of the volume in bytes"`
	UsedBytes *int64 `json:"used_bytes,omitempty" jsonschema:"what the volume holds in bytes, the most an instance measured; absent when none measured it, and from daemons before v3.0.0-rc74"`
}

// ObjectDatastore is what an object holding keys has in common with the
// others: its keys counted and their size, never their names nor values.
type ObjectDatastore struct {
	Keys           int      `json:"keys" jsonschema:"the number of keys"`
	Size           int64    `json:"size" jsonschema:"the size of the keys as stored, encoded or encrypted, in bytes"`
	Share          []string `json:"share,omitzero" jsonschema:"the share keyword as the node evaluates it: the namespaces using the keys, the registry or the store beside the one of the object, * for every one, sorted, at most 100; absent when the keyword is not set, the object then serving its own namespace only"`
	ShareTruncated bool     `json:"share_truncated,omitempty" jsonschema:"whether share was cut to its first 100 namespaces"`
}

// ObjectRegistry is the server the pulls through a registry log in to.
type ObjectRegistry struct {
	Server   string `json:"server" jsonschema:"the server the pulls through the registry log in to, as registry.example.com:5000; at most 1024 code points, a cut one ending with …"`
	Username string `json:"username,omitempty" jsonschema:"the user they log in as, at most 1024 code points; absent when the configuration names none"`
}

// ObjectStore is the tool a store keeps the backups with, and where, its
// URL given without the credentials it may hold.
type ObjectStore struct {
	Type             string `json:"type" jsonschema:"the tool keeping the backups, as plakar or tar; at most 1024 code points"`
	URL              string `json:"url" jsonschema:"where the backups are kept: an absolute path as it is, or a URL given by its scheme, host and path, as sftp://sftp.example/srv/plakar, its user information, query and fragment left out; a URL that is neither, or that does not parse, given by its scheme alone, as s3://…, or as …; at most 1024 code points, a cut one ending with …"`
	UserinfoRedacted bool   `json:"userinfo_redacted,omitempty" jsonschema:"whether the user information of the URL, a user and maybe a password or a token, was left out"`
	QueryRedacted    bool   `json:"query_redacted,omitempty" jsonschema:"whether a query of the URL, which may hold keys, was left out"`
	FragmentRedacted bool   `json:"fragment_redacted,omitempty" jsonschema:"whether a fragment of the URL was left out"`
	URLUnreadable    bool   `json:"url_unreadable,omitempty" jsonschema:"whether the URL was neither an absolute path nor a URL the MCP reads, so given by its scheme alone, or as …: what followed may hold credentials"`
}

type daemonDatastore struct {
	Keys  int      `json:"keys"`
	Size  int64    `json:"size"`
	Share []string `json:"share"`
}

type daemonRegistry struct {
	Server   string `json:"server"`
	Username string `json:"username"`
}

type daemonStore struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

const (
	maxObjectStoreURLRunes  = 1024
	maxObjectDatastoreShare = 100
)

// objectDatastore projects the datastore summary of an object, nil for none.
func objectDatastore(raw *daemonDatastore) *ObjectDatastore {
	if raw == nil {
		return nil
	}
	share := slices.Sorted(slices.Values(raw.Share))
	return &ObjectDatastore{Keys: raw.Keys, Size: raw.Size, Share: share[:min(len(share), maxObjectDatastoreShare)], ShareTruncated: len(share) > maxObjectDatastoreShare}
}

// objectRegistry projects the registry of an object, nil for none.
func objectRegistry(raw *daemonRegistry) *ObjectRegistry {
	if raw == nil {
		return nil
	}
	return &ObjectRegistry{Server: boundedDaemonText(raw.Server, maxObjectStoreURLRunes), Username: boundedDaemonText(raw.Username, maxObjectStoreURLRunes)}
}

// objectStore projects the store of an object, its URL without the
// credentials it may hold, nil for none.
func objectStore(raw *daemonStore) *ObjectStore {
	if raw == nil {
		return nil
	}
	location := redactStoreURL(raw.URL)
	return &ObjectStore{
		Type:             boundedDaemonText(raw.Type, maxObjectStoreURLRunes),
		URL:              boundedDaemonText(location.text, maxObjectStoreURLRunes),
		UserinfoRedacted: location.userinfo,
		QueryRedacted:    location.query,
		FragmentRedacted: location.fragment,
		URLUnreadable:    location.unreadable,
	}
}

type daemonObjectList struct {
	Kind  string             `json:"kind"`
	Items []daemonObjectItem `json:"items"`
}

type daemonObjectItem struct {
	Meta struct {
		Object string `json:"object"`
	} `json:"meta"`
	Data daemonObjectData `json:"data"`
}

type daemonObjectData struct {
	Availability     *string                   `json:"avail"`
	Overall          string                    `json:"overall"`
	Provisioned      string                    `json:"provisioned"`
	Frozen           string                    `json:"frozen"`
	PlacementState   string                    `json:"placement_state"`
	PlacementPolicy  string                    `json:"placement_policy"`
	Orchestrate      string                    `json:"orchestrate"`
	Topology         string                    `json:"topology"`
	Priority         int                       `json:"priority"`
	Scope            []string                  `json:"scope"`
	UpdatedAt        string                    `json:"updated_at"`
	UpInstancesCount int                       `json:"up_instances_count"`
	Instances        map[string]daemonInstance `json:"instances"`
	Datastore        *daemonDatastore          `json:"datastore"`
	Registry         *daemonRegistry           `json:"registry"`
	Store            *daemonStore              `json:"store"`
	Flex             *InstanceFlexConfig       `json:"flex"`
	Pool             string                    `json:"pool"`
	Size             int64                     `json:"size"`
	Used             *int64                    `json:"used"`
}

func (d *daemonObjectData) UnmarshalJSON(data []byte) error {
	data, err := withPluralKeys(data, "instances")
	if err != nil {
		return err
	}
	type plain daemonObjectData
	return json.Unmarshal(data, (*plain)(d))
}

func (s *Service) GetObjectStatus(ctx context.Context, path string) (ObjectStatus, error) {
	reference, err := validateExactObjectPath(path)
	if err != nil {
		return ObjectStatus{}, err
	}

	var response daemonObjectList
	if err := s.client.GetJSON(ctx, "/api/object", url.Values{"path": {reference.Path}}, &response); err != nil {
		return ObjectStatus{}, fmt.Errorf("get object status: %w", err)
	}
	if len(response.Items) == 0 {
		return ObjectStatus{}, fmt.Errorf("object %q was not found or is not visible to the caller%s", reference.Path, s.objectDeletion(ctx, reference))
	}
	if len(response.Items) != 1 || response.Items[0].Meta.Object != reference.Path {
		return ObjectStatus{}, fmt.Errorf("object status returned an unexpected selection for %q", reference.Path)
	}

	data := response.Items[0].Data
	nodes := make([]string, 0, len(data.Instances))
	for node := range data.Instances {
		nodes = append(nodes, node)
	}
	sort.Strings(nodes)
	scope := append([]string{}, data.Scope...)
	sort.Strings(scope)
	var unreported []string
	for _, node := range scope {
		if _, known := data.Instances[node]; !known {
			unreported = append(unreported, node)
		}
	}

	result := ObjectStatus{
		Object:           reference,
		Overall:          data.Overall,
		Provisioned:      data.Provisioned,
		Frozen:           data.Frozen,
		PlacementState:   data.PlacementState,
		PlacementPolicy:  data.PlacementPolicy,
		Orchestrate:      data.Orchestrate,
		Topology:         data.Topology,
		Priority:         data.Priority,
		Scope:            scope,
		UpdatedAt:        data.UpdatedAt,
		UpInstancesCount: data.UpInstancesCount,
		InstanceCount:    len(nodes),
		InstanceNodes:    nodes,
		Instances:        objectStatusInstances(data.Instances, nodes),
		UnreportedNodes:  unreported,

		InstancesTruncated: len(nodes) > maxObjectStatusInstances,
		Datastore:          objectDatastore(data.Datastore),
		Registry:           objectRegistry(data.Registry),
		Store:              objectStore(data.Store),
		Flex:               data.Flex,
	}
	if reference.Kind == "vol" && (data.Pool != "" || data.Size != 0 || data.Used != nil) {
		result.Volume = &ObjectVolume{Pool: boundedDaemonText(data.Pool, maxObjectStoreURLRunes), SizeBytes: data.Size, UsedBytes: data.Used}
	}
	if data.Availability != nil {
		result.Availability = *data.Availability
	}
	result.Provenance = s.newProvenance()
	return result, nil
}

func validateExactObjectPath(path string) (ClusterObjectReference, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return ClusterObjectReference{}, fmt.Errorf("object path is required")
	}
	if len(path) > maxObjectSelectorLength {
		return ClusterObjectReference{}, fmt.Errorf("object path exceeds %d characters", maxObjectSelectorLength)
	}
	if hasSelectorCharacters(path) {
		return ClusterObjectReference{}, fmt.Errorf("object path %q holds characters of a selector: give one exact path; list_cluster_objects selects several", path)
	}
	reference, err := parseClusterObjectReference(path)
	if err != nil {
		return ClusterObjectReference{}, fmt.Errorf("invalid object path %q: %w", path, err)
	}
	return reference, nil
}

// objectSelectorCharacters are those a selector holds and an object path
// never does: a pattern, an alternative, a conjunction, a negation, a
// configuration term or a space. The daemon expands the path of a request as
// a selector, configuration terms included, which compare values the MCP
// never returns: an exact path holding one is refused before the call.
const objectSelectorCharacters = "*?[],\\+!=:<> \t"

// hasSelectorCharacters says whether path holds a character of a selector.
func hasSelectorCharacters(path string) bool {
	return strings.ContainsAny(path, objectSelectorCharacters)
}
