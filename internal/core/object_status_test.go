package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

type recordingJSONGetter struct {
	t       *testing.T
	path    string
	query   url.Values
	payload string
	calls   int
}

func (f *recordingJSONGetter) GetJSON(_ context.Context, path string, query url.Values, output any) error {
	recordRoute("GET", path)
	f.t.Helper()
	f.calls++
	if path != f.path {
		f.t.Errorf("got path %q, want %q", path, f.path)
	}
	if !reflect.DeepEqual(query, f.query) {
		f.t.Errorf("got query %#v, want %#v", query, f.query)
	}
	return json.Unmarshal([]byte(f.payload), output)
}

func TestGetObjectStatus(t *testing.T) {
	client := &recordingJSONGetter{
		t:     t,
		path:  "/api/object",
		query: url.Values{"path": {"prod/svc/mysql"}},
		payload: `{
			"kind": "ObjectList",
			"items": [{
				"kind": "ObjectItem",
				"meta": {"object": "prod/svc/mysql"},
				"data": {
					"avail": "down", "overall": "warn", "provisioned": "true",
					"frozen": "unfrozen", "placement_state": "non-optimal",
					"placement_policy": "nodes order", "orchestrate": "ha", "topology": "failover",
					"priority": 50, "scope": ["node-b", "node-a"],
					"updated_at": "2026-07-15T10:00:00Z", "up_instances_count": 0,
					"instances": {"node-b": {}, "node-a": {}}
				}
			}]
		}`,
	}

	result, err := New(client).GetObjectStatus(context.Background(), " prod/svc/mysql ")
	if err != nil {
		t.Fatalf("get object status: %v", err)
	}
	if result.Availability != "down" || result.InstanceCount != 2 {
		t.Fatalf("got unexpected object status %+v", result)
	}
	if !reflect.DeepEqual(result.Scope, []string{"node-a", "node-b"}) || !reflect.DeepEqual(result.InstanceNodes, []string{"node-a", "node-b"}) {
		t.Errorf("got unsorted scope or instances %+v", result)
	}
}

func TestGetObjectStatusRejectsMissingObject(t *testing.T) {
	client := &recordingJSONGetter{t: t, path: "/api/object", query: url.Values{"path": {"prod/svc/missing"}}, payload: `{"items": []}`}
	if _, err := New(client).GetObjectStatus(context.Background(), "prod/svc/missing"); err == nil {
		t.Fatal("expected missing object error")
	}
}

// An exact path holding characters of a selector is refused before the
// call: the daemon would expand it, configuration terms included.
func TestGetObjectStatusRefusesASelector(t *testing.T) {
	for _, path := range []string{"cluster+cluster.secret>=m", "prod/sec/s+data.password=x", "prod/svc/*", "prod/svc/a,prod/svc/b", "!prod/svc/a", "prod/svc/a b"} {
		client := &recordingJSONGetter{t: t, path: "/api/object"}
		_, err := New(client).GetObjectStatus(context.Background(), path)
		if err == nil || !strings.Contains(err.Error(), "characters of a selector") {
			t.Errorf("path %q: got error %v, want a refusal of a selector", path, err)
		}
		if client.calls != 0 {
			t.Errorf("path %q: got %d daemon calls, want none", path, client.calls)
		}
	}
}

// An object holding keys tells its keys counted, their size and its share,
// a registry its server, and a store its tool and its URL, without the
// credentials the URL may hold; the other kinds and older daemons give none.
func TestGetObjectStatusTellsWhatAnObjectHoldingKeysIs(t *testing.T) {
	var many []string
	for i := range 101 {
		many = append(many, fmt.Sprintf(`"ns%03d"`, 100-i))
	}
	for _, test := range []struct {
		name, path, data string
		want             []string
		absent           []string
	}{
		{name: "sec", path: "prod/sec/db",
			data: `"datastore":{"keys":3,"size":1250,"share":["test","*","dev"]}`,
			want: []string{`"datastore":{"keys":3,"size":1250,"share":["*","dev","test"]}`}, absent: []string{`"registry"`, `"store"`, `"share_truncated"`}},
		{name: "share cut", path: "prod/cfg/app",
			data: `"datastore":{"keys":1,"size":5,"share":[` + strings.Join(many, ",") + `]}`,
			want: []string{`"share":["ns000","ns001",`, `"ns099"],"share_truncated":true}`}, absent: []string{`"ns100"`}},
		{name: "registry", path: "system/registry/hub",
			data: `"datastore":{"keys":1,"size":80},"registry":{"server":"registry.example.com:5000","username":"puller"}`,
			want: []string{`"datastore":{"keys":1,"size":80}`, `"registry":{"server":"registry.example.com:5000","username":"puller"}`}, absent: []string{`"store"`, `"share"`}},
		{name: "long registry", path: "system/registry/long",
			data: `"registry":{"server":"` + strings.Repeat("s", 3000) + `","username":"` + strings.Repeat("u", 3000) + `"}`,
			want: []string{`"server":"` + strings.Repeat("s", 1023) + `…"`, `"username":"` + strings.Repeat("u", 1023) + `…"`}},
		{name: "store", path: "system/store/backup",
			data:   `"datastore":{"keys":2,"size":200},"store":{"type":"plakar","url":"sftp://backup:hunter2@sftp.example/srv/plakar?key=s3cr3t#f7x9"}`,
			want:   []string{`"store":{"type":"plakar","url":"sftp://sftp.example/srv/plakar","userinfo_redacted":true,"query_redacted":true,"fragment_redacted":true}`},
			absent: []string{"hunter2", "s3cr3t", "f7x9", "backup@"}},
		{name: "long store type", path: "system/store/long",
			data: `"store":{"type":"` + strings.Repeat("t", 2000) + `","url":"/srv/plakar"}`,
			want: []string{`"type":"` + strings.Repeat("t", 1023) + `…","url":"/srv/plakar"}`}},
		{name: "svc or older daemon", path: "prod/svc/app", data: `"avail":"up"`,
			absent: []string{`"datastore"`, `"registry"`, `"store"`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &recordingJSONGetter{t: t, path: "/api/object", query: url.Values{"path": {test.path}},
				payload: `{"kind":"ObjectList","items":[{"kind":"ObjectItem","meta":{"object":"` + test.path + `"},"data":{"priority":50,"scope":["node-a"],"updated_at":"2026-12-04T10:00:00Z","instances":{"node-a":{}},` + test.data + `}}]}`}
			result, err := New(client).GetObjectStatus(context.Background(), test.path)
			if err != nil {
				t.Fatalf("get object status: %v", err)
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range test.want {
				if !strings.Contains(string(encoded), want) {
					t.Errorf("missing %s: %.600s", want, encoded)
				}
			}
			for _, absent := range test.absent {
				if strings.Contains(string(encoded), absent) {
					t.Errorf("unexpected %s: %.600s", absent, encoded)
				}
			}
		})
	}
}

// The URL of a store is given as om3 accepts it: an absolute path as it is,
// a <scheme>:// URL without its user information, query and fragment, and
// anything else by its scheme alone, or not at all, bounded.
func TestObjectStoreLeavesTheCredentialsOfItsURLOut(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want ObjectStore
	}{
		{raw: "", want: ObjectStore{}},
		{raw: "/srv/plakar", want: ObjectStore{URL: "/srv/plakar"}},
		{raw: "/srv/plakar#1", want: ObjectStore{URL: "/srv/plakar#1"}},
		{raw: "/srv/a?b", want: ObjectStore{URL: "/srv/a?b"}},
		{raw: "/srv/100%/back up", want: ObjectStore{URL: "/srv/100%/back up"}},
		{raw: "fs:///srv/plakar", want: ObjectStore{URL: "fs:///srv/plakar"}},
		{raw: "sftp://sftp.example/srv/plakar", want: ObjectStore{URL: "sftp://sftp.example/srv/plakar"}},
		{raw: "sftp://backup@sftp.example/srv/plakar", want: ObjectStore{URL: "sftp://sftp.example/srv/plakar", UserinfoRedacted: true}},
		{raw: "s3://AKIA:secret@s3.example/bucket", want: ObjectStore{URL: "s3://s3.example/bucket", UserinfoRedacted: true}},
		{raw: "https://ghp_tokenAsUser@git.example/repo", want: ObjectStore{URL: "https://git.example/repo", UserinfoRedacted: true}},
		{raw: "sftp://user%3Ahunter2@host/srv", want: ObjectStore{URL: "sftp://host/srv", UserinfoRedacted: true}},
		{raw: "s3://s3.example/bucket?access_key=AKIA&secret_key=secret", want: ObjectStore{URL: "s3://s3.example/bucket", QueryRedacted: true}},
		{raw: "s3://s3.example/bucket?", want: ObjectStore{URL: "s3://s3.example/bucket", QueryRedacted: true}},
		{raw: "s3://s3.example/bucket#", want: ObjectStore{URL: "s3://s3.example/bucket", FragmentRedacted: true}},
		{raw: "sftp://u:p@[bad/srv", want: ObjectStore{URL: "sftp://…", URLUnreadable: true}},
		{raw: "backup:hunter2@sftp.example:/srv/plakar", want: ObjectStore{URL: "…", URLUnreadable: true}},
		{raw: "s3:AKIA:secret@s3.example/bucket", want: ObjectStore{URL: "…", URLUnreadable: true}},
		{raw: "my_user:hunter2@backup.example://srv", want: ObjectStore{URL: "…", URLUnreadable: true}},
		{raw: "my_user:hunter2@host/x?u=http://y", want: ObjectStore{URL: "…", URLUnreadable: true}},
		{raw: "%zz:hunter2@host://x", want: ObjectStore{URL: "…", URLUnreadable: true}},
		{raw: "relative/dir", want: ObjectStore{URL: "…", URLUnreadable: true}},
		{raw: "file:///" + strings.Repeat("d", 2000), want: ObjectStore{URL: "file:///" + strings.Repeat("d", 1015) + "…"}},
		{raw: strings.Repeat("s", 2000) + "://u:p@[bad", want: ObjectStore{URL: strings.Repeat("s", 1023) + "…", URLUnreadable: true}},
	} {
		test.want.Type = "plakar"
		if got := objectStore(&daemonStore{Type: "plakar", URL: test.raw}); *got != test.want {
			t.Errorf("%.40s: got %+v, want %+v", test.raw, *got, test.want)
		}
	}
	if objectStore(nil) != nil || objectRegistry(nil) != nil || objectDatastore(nil) != nil {
		t.Error("an absent block is not absent")
	}
}

// An object whose instance runs on a node the daemon answering ignores is
// told down by the daemon: the node is named.
func TestObjectStatusNamesTheNodesUnreported(t *testing.T) {
	for instances, want := range map[string]string{
		`"n1":{"status":{"avail":"down"}}`:                                "n2",
		`"n1":{"status":{"avail":"down"}},"n2":{"status":{"avail":"up"}}`: "",
	} {
		service := New(&recordingJSONGetter{t: t, path: "/api/object", query: url.Values{"path": {"prod/svc/app"}}, payload: `{"items":[{"meta":{"object":"prod/svc/app"},"data":{"avail":"down","scope":["n2","n1"],"instances":{` + instances + `}}}]}`})
		status, err := service.GetObjectStatus(context.Background(), "prod/svc/app")
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(status.UnreportedNodes, ","); got != want {
			t.Errorf("unreported nodes %q, want %q", got, want)
		}
	}
}

func TestGetObjectStatusGivesTheFlexAndTheVolume(t *testing.T) {
	read := func(path, data string) ObjectStatus {
		t.Helper()
		client := &recordingJSONGetter{t: t, path: "/api/object", query: url.Values{"path": {path}}, payload: `{"items":[{"meta":{"object":"` + path + `"},"data":` + data + `}]}`}
		result, err := New(client).GetObjectStatus(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	flex := read("prod/svc/app", `{"avail":"up","topology":"flex","flex":{"target":2,"min":1,"max":3}}`)
	if flex.Flex == nil || *flex.Flex.Target != 2 || *flex.Flex.Min != 1 || *flex.Flex.Max != 3 || flex.Volume != nil {
		t.Errorf("flex %+v, volume %+v", flex.Flex, flex.Volume)
	}
	vol := read("prod/vol/data", `{"avail":"up","topology":"failover","pool":"p1","size":1024,"used":0}`)
	if vol.Flex != nil || vol.Volume == nil || vol.Volume.Pool != "p1" || vol.Volume.SizeBytes != 1024 || vol.Volume.UsedBytes == nil || *vol.Volume.UsedBytes != 0 {
		t.Errorf("flex %+v, volume %+v", vol.Flex, vol.Volume)
	}
	if vol := read("prod/vol/data", `{"avail":"up","pool":"p1","size":1024}`); vol.Volume.UsedBytes != nil {
		t.Errorf("a volume not measured is given as empty")
	}
	if vol := read("prod/vol/data", `{"avail":"up","size":1024,"used":512}`); vol.Volume == nil || vol.Volume.SizeBytes != 1024 || *vol.Volume.UsedBytes != 512 {
		t.Errorf("a volume of no pool lost its size: %+v", vol.Volume)
	}
	if vol := read("prod/vol/data", `{"avail":"up"}`); vol.Volume != nil {
		t.Errorf("volume %+v given for a daemon that gives none", vol.Volume)
	}
}
