package core

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// daemonTombstoneList are the records the daemon keeps of deletes and purges,
// one per node that deleted its instance.
type daemonTombstoneList struct {
	Items []struct {
		OrchestrationID string `json:"orchestration_id"`
		Path            string `json:"path"`
		Kind            string `json:"kind"`
		DeletedAt       string `json:"deleted_at"`
	} `json:"items"`
}

// objectDeletion says, for an object not found, when its last delete or purge
// was asked for, as the tombstones of the daemon tell. It is empty when they
// tell nothing, which proves nothing: a daemon, from v3.0.0-rc68 on, writes one
// only when a peer may still hold the configuration, and removes it as soon as
// every peer was seen deleting its instance, a day later otherwise. A read that
// fails tells nothing either: the object not found is what the caller must
// know.
func (s *Service) objectDeletion(ctx context.Context, reference ClusterObjectReference) string {
	var response daemonTombstoneList
	if err := s.client.GetJSON(ctx, "/api/cluster/tombstone", nil, &response); err != nil {
		return ""
	}
	var last time.Time
	told := ""
	for _, item := range response.Items {
		deleted, err := parseClusterObjectReference(item.Path)
		if err != nil || deleted.Path != reference.Path || !daemonExecutionUUIDPattern.MatchString(item.OrchestrationID) {
			continue
		}
		action, ok := map[string]string{"deleted": "delete", "purged": "purge"}[item.Kind]
		at, err := time.Parse(time.RFC3339Nano, item.DeletedAt)
		if !ok || err != nil || !at.After(last) {
			continue
		}
		last = at
		told = fmt.Sprintf("; the %s of an object of this path was asked for at %s, orchestration %s", action, at.UTC().Format(time.RFC3339), strings.ToLower(item.OrchestrationID))
	}
	return told
}
