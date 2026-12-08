package core

import (
	"context"
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The API 5.0.0 of om3 answers in the singular the maps the daemons before
// answer in the plural: the same answer, read either way, gives the same.
func TestGetInstanceStatusReadsTheMapsOfTheAPI5(t *testing.T) {
	singular := strings.NewReplacer(
		`"claims":`, `"claim":`, `"subsets":`, `"subset":`, `"resources":`, `"resource":`,
	).Replace(instanceStatusPayload)
	singular = strings.Replace(singular, `"preserved":false`,
		`"preserved":false,"parent":{"prod/svc/db":"up"},"child":{"prod/svc/web":"down"}`, 1)
	plural := strings.Replace(instanceStatusPayload, `"preserved":false`,
		`"preserved":false,"parents":{"prod/svc/db":"up"},"children":{"prod/svc/web":"down"}`, 1)
	read := func(payload string) string {
		client := &recordingJSONGetter{
			t: t, path: "/api/node/name/node-a/instance/path/prod/svc/app", query: url.Values{}, payload: payload,
		}
		service := New(client)
		service.now = func() time.Time { return time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC) }
		result, err := service.GetInstanceStatus(context.Background(), GetInstanceStatusOptions{Path: "prod/svc/app", Node: "node-a"})
		if err != nil {
			t.Fatalf("get instance status: %v", err)
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("marshal instance status: %v", err)
		}
		return string(encoded)
	}
	before, after := read(plural), read(singular)
	if before != after {
		t.Fatalf("the API 5.0.0 read otherwise:\nbefore: %s\nafter:  %s", before, after)
	}
	for _, want := range []string{`"resources":{"app#1"`, `"claims":{`, `"subsets":{}`, `"parents":{"prod/svc/db":"up"}`, `"children":{"prod/svc/web":"down"}`} {
		if !strings.Contains(after, want) {
			t.Errorf("output missing %s: %s", want, after)
		}
	}
}

func TestDaemonAnswersReadTheMapsOfTheAPI5(t *testing.T) {
	cases := []struct {
		name             string
		plural, singular string
		value            func(string) any
	}{
		{"instance status", `{"avail":"up","resources":{"fs#1":{"status":"up"}}}`, `{"avail":"up","resource":{"fs#1":{"status":"up"}}}`,
			func(data string) any {
				var v daemonInstanceStatus
				decode(t, data, &v)
				return v
			}},
		{"cluster instance status", `{"avail":"up","resources":{"fs#1":{"status":"up"}}}`, `{"avail":"up","resource":{"fs#1":{"status":"up"}}}`,
			func(data string) any {
				var v clusterInstanceStatus
				decode(t, data, &v)
				return v
			}},
		{"object", `{"avail":"up","instances":{"node-a":{}}}`, `{"avail":"up","instance":{"node-a":{}}}`,
			func(data string) any {
				var v daemonObjectData
				decode(t, data, &v)
				return v
			}},
		{"pool volume", `{"path":"ns/vol/v","charges":{"pool-b":10}}`, `{"path":"ns/vol/v","charge":{"pool-b":10}}`,
			func(data string) any {
				var v daemonPoolVolume
				decode(t, data, &v)
				return v
			}},
		{"resource config", `{"is_shared":true,"holds":{"ip":["10.0.0.1"]}}`, `{"is_shared":true,"hold":{"ip":["10.0.0.1"]}}`,
			func(data string) any {
				var v daemonResourceConfig
				decode(t, data, &v)
				return v
			}},
		{"resource status", `{"type":"ip","holds":{"ip":["10.0.0.1"]}}`, `{"type":"ip","hold":{"ip":["10.0.0.1"]}}`,
			func(data string) any {
				var v daemonResourceStatus
				decode(t, data, &v)
				return v
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before, after := c.value(c.plural), c.value(c.singular)
			if !reflect.DeepEqual(before, after) {
				t.Errorf("the API 5.0.0 read otherwise:\nbefore: %+v\nafter:  %+v", before, after)
			}
			if reflect.DeepEqual(before, c.value(`{}`)) {
				t.Errorf("the map was not read: %+v", before)
			}
		})
	}
}

func TestWithPluralKeysKeepsThePluralAndOtherKeys(t *testing.T) {
	data := []byte(`{"resources":{"a":1},"resource":{"b":2},"subset":"x"}`)
	got, err := withPluralKeys(data, "resources")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Errorf("the plural is the answer of a daemon before: kept as it is, got %s", got)
	}
	got, err = withPluralKeys([]byte(`[1,2]`), "resources")
	if err != nil || string(got) != `[1,2]` {
		t.Errorf("not an object: decoded as it is, got %s, %v", got, err)
	}
}

func decode(t *testing.T, data string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(data), v); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
}
