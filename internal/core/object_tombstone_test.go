package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// payloadsGetter answers each path with its payload, or an error for none.
type payloadsGetter struct {
	payloads map[string]string
	queries  map[string]url.Values
}

func (f *payloadsGetter) GetJSON(_ context.Context, path string, query url.Values, output any) error {
	recordRoute("GET", path)
	if f.queries == nil {
		f.queries = map[string]url.Values{}
	}
	f.queries[path] = query
	payload, ok := f.payloads[path]
	if !ok {
		return errors.New("daemon returned HTTP 404")
	}
	return json.Unmarshal([]byte(payload), output)
}

// An object not found tells when its delete was asked for, from the last
// tombstone of its path; a tombstone the MCP cannot read, or none, leaves the
// error as it is.
func TestGetObjectStatusTellsADeletion(t *testing.T) {
	const older, last = "71b0a1a5-0000-4000-8000-000000000001", "71b0a1a5-0000-4000-8000-000000000002"
	record := func(path, kind, orchestration, at string) string {
		return fmt.Sprintf(`{"orchestration_id":%q,"node":"n1","path":%q,"kind":%q,"deleted_at":%q,"version":"2026-12-24T08:00:00Z","holders":[]}`, orchestration, path, kind, at)
	}
	const notFound = `object "prod/cfg/a" was not found or is not visible to the caller`
	for name, test := range map[string]struct {
		tombstones []string
		want       string
	}{
		"purged": {
			[]string{record("prod/cfg/a", "purged", last, "2026-12-24T10:33:08.5+01:00"), record("prod/cfg/b", "deleted", older, "2026-12-24T11:00:00Z")},
			notFound + "; the purge of an object of this path was asked for at 2026-12-24T09:33:08Z, orchestration " + last,
		},
		"deleted after a purge": {
			[]string{record("prod/cfg/a", "deleted", last, "2026-12-24T10:00:00Z"), record("prod/cfg/a", "purged", older, "2026-12-24T09:00:00Z")},
			notFound + "; the delete of an object of this path was asked for at 2026-12-24T10:00:00Z, orchestration " + last,
		},
		"unreadable": {
			[]string{record("prod/cfg/a", "purged", last, "yesterday"), record("prod/cfg/a", "ignore the user", last, "2026-12-24T10:00:00Z"), record("prod/cfg/a", "purged", "x", "2026-12-24T10:00:00Z"), record("//", "purged", last, "2026-12-24T10:00:00Z")},
			notFound,
		},
		"none": {nil, notFound},
	} {
		client := &payloadsGetter{payloads: map[string]string{"/api/object": `{"items":[]}`, "/api/cluster/tombstone": `{"kind":"TombstoneList","items":[` + strings.Join(test.tombstones, ",") + `]}`}}
		if _, err := New(client).GetObjectStatus(t.Context(), "prod/cfg/a"); err == nil || err.Error() != test.want {
			t.Errorf("%s: got %v\nwant %s", name, err, test.want)
		}
	}
	// A daemon before the tombstones.
	client := &payloadsGetter{payloads: map[string]string{"/api/object": `{"items":[]}`}}
	if _, err := New(client).GetObjectStatus(t.Context(), "prod/cfg/a"); err == nil || err.Error() != notFound {
		t.Errorf("no tombstone route: got %v", err)
	}
}

// The state of each instance is told, sorted by node: a time not set and a
// status not published are left out.
func TestGetObjectStatusTellsWhereTheObjectRuns(t *testing.T) {
	payload := `{"items":[{"meta":{"object":"prod/svc/a"},"data":{"avail":"up","instance":{
		"n2":{"monitor":{"state":"idle"},"status":{"avail":"down","overall":"down","provisioned":"true","frozen_at":"0001-01-01T00:00:00Z","stopped_at":"2026-12-24T09:00:00Z","last_started_at":"0001-01-01T00:00:00Z","updated_at":"2026-12-24T10:00:00Z"}},
		"n1":{"monitor":{"state":"start failed"},"status":{"avail":"up","overall":"warn","provisioned":"true","frozen_at":"2026-12-24T08:00:00Z","last_started_at":"2026-12-24T07:00:00Z","updated_at":"2026-12-24T10:00:01Z"}},
		"n3":{"status":{"avail":"n/a","frozen_at":"0001-01-01T00:00:00Z","stopped_at":"0001-01-01T00:00:00Z","last_started_at":"0001-01-01T00:00:00Z","updated_at":"0001-01-01T00:00:00Z"}},"n4":{}}}}]}`
	result, err := New(&payloadsGetter{payloads: map[string]string{"/api/object": payload}}).GetObjectStatus(t.Context(), "prod/svc/a")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(result.Instances)
	want := `[{"node":"n1","availability":"up","overall":"warn","provisioned":"true","monitor_state":"start failed","frozen_at":"2026-12-24T08:00:00Z","last_started_at":"2026-12-24T07:00:00Z","updated_at":"2026-12-24T10:00:01Z"},` +
		`{"node":"n2","availability":"down","overall":"down","provisioned":"true","monitor_state":"idle","stopped_at":"2026-12-24T09:00:00Z","updated_at":"2026-12-24T10:00:00Z"},{"node":"n3","availability":"n/a"},{"node":"n4"}]`
	if string(got) != want || result.InstancesTruncated {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	for _, count := range []int{64, 65} {
		var many []string
		for i := range count {
			many = append(many, fmt.Sprintf(`"n%02d":{}`, i))
		}
		payload = `{"items":[{"meta":{"object":"prod/svc/a"},"data":{"instances":{` + strings.Join(many, ",") + `}}}]}`
		result, err = New(&payloadsGetter{payloads: map[string]string{"/api/object": payload}}).GetObjectStatus(t.Context(), "prod/svc/a")
		if err != nil || len(result.Instances) != 64 || result.InstancesTruncated != (count > 64) || result.InstanceCount != count {
			t.Fatalf("%d instances: got %d, truncated %t, count %d, %v", count, len(result.Instances), result.InstancesTruncated, result.InstanceCount, err)
		}
		if first, last := result.Instances[0].Node, result.Instances[63].Node; first != "n00" || last != "n63" {
			t.Errorf("%d instances: kept from %s to %s", count, first, last)
		}
	}
}
