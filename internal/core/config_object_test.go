package core

import (
	"context"
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestGetObjectConfig(t *testing.T) {
	client := &recordingJSONGetter{
		t:    t,
		path: "/api/object/path/example/svc/cache/config",
		query: url.Values{
			"evaluate": {"false"},
			"kw":       {"container#redis.image", "container#redis.image_pull_policy"},
		},
		payload: `{
			"kind":"KeywordList",
			"items":[
				{"object":"example/svc/cache","node":"","keyword":"container#redis.image_pull_policy","value":"once","evaluated_as":""},
				{"object":"example/svc/cache","node":"","keyword":"container#redis.image","value":"redis:7-alpine","evaluated_as":""}
			]
		}`,
	}

	result, err := New(client).GetObjectConfig(context.Background(), GetObjectConfigOptions{
		Path: " example/svc/cache ",
		Keywords: []string{
			" container#redis.image_pull_policy ",
			"container#redis.image",
			"container#redis.image",
		},
	})
	if err != nil {
		t.Fatalf("get object config: %v", err)
	}
	if result.Object.Path != "example/svc/cache" || result.Total != 2 || result.Count != 2 || result.Truncated || result.ValuesTruncated != 0 {
		t.Fatalf("got unexpected object config metadata %+v", result)
	}
	wantFilter := []string{"container#redis.image", "container#redis.image_pull_policy"}
	if !reflect.DeepEqual(result.KeywordFilter, wantFilter) {
		t.Errorf("got keyword filter %#v, want %#v", result.KeywordFilter, wantFilter)
	}
	wantItems := []ObjectConfigKeyword{
		{Keyword: "container#redis.image", Value: "redis:7-alpine"},
		{Keyword: "container#redis.image_pull_policy", Value: "once"},
	}
	if !reflect.DeepEqual(result.Items, wantItems) {
		t.Errorf("got items %#v, want %#v", result.Items, wantItems)
	}
}

func TestGetObjectConfigBoundsItemsAndValues(t *testing.T) {
	longValue := strings.Repeat("é", maxObjectConfigValueRunes+1)
	client := &recordingJSONGetter{
		t:     t,
		path:  "/api/object/path/example/svc/cache/config",
		query: url.Values{"evaluate": {"false"}},
		payload: `{
			"kind":"KeywordList",
			"items":[
				{"object":"example/svc/cache","keyword":"z.option","value":"omitted","evaluated_as":""},
				{"object":"example/svc/cache","keyword":"a.option","value":` + quoteJSON(t, longValue) + `,"evaluated_as":""}
			]
		}`,
	}

	result, err := New(client).GetObjectConfig(context.Background(), GetObjectConfigOptions{
		Path: "example/svc/cache", Limit: 1,
	})
	if err != nil {
		t.Fatalf("get object config: %v", err)
	}
	if result.Total != 2 || result.Count != 1 || !result.Truncated || result.ValuesTruncated != 1 {
		t.Fatalf("got unexpected bounded metadata %+v", result)
	}
	if got := []rune(result.Items[0].Value); len(got) != maxObjectConfigValueRunes || got[len(got)-1] != '…' || !result.Items[0].ValueTruncated {
		t.Errorf("value was not bounded by runes: length=%d item=%+v", len(got), result.Items[0])
	}
}

func TestGetObjectConfigAppliesAggregateValueBudget(t *testing.T) {
	response := daemonObjectConfig{Kind: "KeywordList"}
	for index := 0; index < 17; index++ {
		response.Items = append(response.Items, daemonObjectConfigItem{
			Object:  "example/svc/cache",
			Keyword: "option." + string(rune('a'+index)),
			Value:   strings.Repeat("x", maxObjectConfigValueRunes),
		})
	}
	payload, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("marshal daemon response: %v", err)
	}
	client := &recordingJSONGetter{
		t: t, path: "/api/object/path/example/svc/cache/config",
		query: url.Values{"evaluate": {"false"}}, payload: string(payload),
	}

	result, err := New(client).GetObjectConfig(context.Background(), GetObjectConfigOptions{Path: "example/svc/cache"})
	if err != nil {
		t.Fatalf("get object config: %v", err)
	}
	if result.Count != 17 || result.Truncated || result.ValuesTruncated != 1 {
		t.Fatalf("got unexpected aggregate budget metadata %+v", result)
	}
	if result.Items[16].Value != "" || !result.Items[16].ValueTruncated {
		t.Errorf("last value was not omitted after exhausting aggregate budget: %+v", result.Items[16])
	}
}

func TestGetObjectConfigRejectsInvalidInputBeforeDaemonCall(t *testing.T) {
	tests := []struct {
		name    string
		options GetObjectConfigOptions
	}{
		{name: "limit", options: GetObjectConfigOptions{Path: "example/svc/cache", Limit: maxGetObjectConfigLimit + 1}},
		{name: "empty keyword", options: GetObjectConfigOptions{Path: "example/svc/cache", Keywords: []string{" "}}},
		{name: "long keyword", options: GetObjectConfigOptions{Path: "example/svc/cache", Keywords: []string{strings.Repeat("x", maxObjectConfigKeywordLength+1)}}},
		{name: "too many keywords", options: GetObjectConfigOptions{Path: "example/svc/cache", Keywords: make([]string, maxObjectConfigKeywordFilters+1)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &recordingJSONGetter{t: t}
			if _, err := New(client).GetObjectConfig(context.Background(), test.options); err == nil {
				t.Fatal("GetObjectConfig succeeded, want an error")
			}
			if client.calls != 0 {
				t.Fatalf("got %d daemon calls, want 0", client.calls)
			}
		})
	}
}

func TestGetObjectConfigRejectsUnexpectedDaemonData(t *testing.T) {
	tests := []struct {
		name    string
		payload string
	}{
		{name: "kind", payload: `{"kind":"OtherList","items":[]}`},
		{name: "object", payload: `{"kind":"KeywordList","items":[{"object":"lab/svc/other","keyword":"id","value":"1"}]}`},
		{name: "empty keyword", payload: `{"kind":"KeywordList","items":[{"object":"example/svc/cache","keyword":"","value":"1"}]}`},
		{name: "evaluated value", payload: `{"kind":"KeywordList","items":[{"object":"example/svc/cache","keyword":"id","value":"1","evaluated":"1","evaluated_as":"node-a"}]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &recordingJSONGetter{
				t: t, path: "/api/object/path/example/svc/cache/config",
				query: url.Values{"evaluate": {"false"}}, payload: test.payload,
			}
			if _, err := New(client).GetObjectConfig(context.Background(), GetObjectConfigOptions{Path: "example/svc/cache"}); err == nil {
				t.Fatal("GetObjectConfig succeeded, want an error")
			}
		})
	}
}

func quoteJSON(t *testing.T, value string) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal JSON string: %v", err)
	}
	return string(payload)
}

// The data keys of a sec are secrets: they are left out, counted, and a
// filter naming one is refused before the call. Those of a cfg stay.
func TestGetObjectConfigLeavesOutTheKeysOfASecret(t *testing.T) {
	payload := `{"kind":"KeywordList","items":[
		{"object":"test/sec/web","node":"","keyword":"data.private_key","value":"crypt:AAAA","evaluated_as":""},
		{"object":"test/sec/web","node":"","keyword":"cn","value":"web.example.com","evaluated_as":""},
		{"object":"test/sec/web","node":"","keyword":"data.certificate","value":"crypt:BBBB","evaluated_as":""}]}`
	client := &recordingJSONGetter{t: t, path: "/api/object/path/test/sec/web/config", query: url.Values{"evaluate": {"false"}}, payload: payload}
	result, err := New(client).GetObjectConfig(context.Background(), GetObjectConfigOptions{Path: "test/sec/web", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || result.Count != 1 || result.Truncated || result.Items[0].Keyword != "cn" || result.DataKeysOmitted != 2 || result.DataKeysNote == "" {
		t.Fatalf("got %+v", result)
	}
	for _, keyword := range []string{"data.private_key", "DATA.certificate"} {
		getter := &recordingJSONGetter{t: t}
		if _, err := New(getter).GetObjectConfig(context.Background(), GetObjectConfigOptions{Path: "test/usr/jane", Keywords: []string{keyword}}); err == nil || !strings.Contains(err.Error(), "list_object_data_keys") || getter.calls != 0 {
			t.Fatalf("%s: %v", keyword, err)
		}
	}
	cfg := strings.ReplaceAll(payload, "test/sec/web", "test/cfg/web")
	client = &recordingJSONGetter{t: t, path: "/api/object/path/test/cfg/web/config", query: url.Values{"evaluate": {"false"}}, payload: cfg}
	result, err = New(client).GetObjectConfig(context.Background(), GetObjectConfigOptions{Path: "test/cfg/web"})
	if err != nil || result.Total != 3 || result.DataKeysOmitted != 0 || result.DataKeysNote != "" {
		t.Fatalf("cfg: %+v %v", result, err)
	}
}

// The secret keywords are left out of the response and counted, set but
// not returned; the others stay.
func TestGetObjectConfigLeavesOutTheSecretKeywords(t *testing.T) {
	payload := `{"kind":"KeywordList","items":[
		{"object":"cluster","node":"","keyword":"cluster.secret","value":"s3cr3t-value","evaluated_as":""},
		{"object":"cluster","node":"","keyword":"cluster.secret@dev5n1","value":"sc0ped-value","evaluated_as":""},
		{"object":"cluster","node":"","keyword":"CLUSTER.SECRET@dev5n2","value":"upp3r-value","evaluated_as":""},
		{"object":"cluster","node":"","keyword":"node.uuid","value":"0f5c3a1e-uuid-value","evaluated_as":""},
		{"object":"cluster","node":"","keyword":"cluster.name","value":"dev5","evaluated_as":""}]}`
	client := &recordingJSONGetter{t: t, path: "/api/object/path/root/ccfg/cluster/config", query: url.Values{"evaluate": {"false"}}, payload: payload}
	result, err := New(client).GetObjectConfig(context.Background(), GetObjectConfigOptions{Path: "cluster"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || result.Count != 1 || result.Truncated || result.Items[0].Keyword != "cluster.name" || result.SecretsOmitted != 4 {
		t.Fatalf("got %+v", result)
	}
	if out, _ := json.Marshal(result); strings.Contains(string(out), "s3cr3t-value") || strings.Contains(string(out), "sc0ped-value") || strings.Contains(string(out), "upp3r-value") || strings.Contains(string(out), "uuid-value") {
		t.Fatalf("a secret was returned: %s", out)
	}
}

// The keys of a registry, a store and an array are secrets as those of a
// sec, and the url of a store is given without its credentials, before it is
// bounded, in a store object and in a store#<name> section of the cluster.
func TestGetObjectConfigLeavesOutTheCredentialsOfAStore(t *testing.T) {
	longPassword := strings.Repeat("7", 70000)
	for _, test := range []struct {
		name, path, endpoint, payload string
		want, absent                  []string
		omitted                       int
	}{
		{name: "store", path: "system/store/backup", endpoint: "/api/object/path/system/store/backup/config", omitted: 1,
			payload: `{"kind":"KeywordList","items":[
				{"object":"system/store/backup","node":"","keyword":"data.password","value":"crypt:AAAA","evaluated_as":""},
				{"object":"system/store/backup","node":"","keyword":"url","value":"ftp://backup:hunter2@ftp.example/srv?k=s3cr3t","evaluated_as":""},
				{"object":"system/store/backup","node":"dev5n1","keyword":"url@dev5n1","value":"backup:hunter2@sftp.example:/srv","evaluated_as":""},
				{"object":"system/store/backup","node":"","keyword":"type","value":"plakar","evaluated_as":""}]}`,
			want: []string{`{"keyword":"type","value":"plakar","node":"","value_truncated":false}`,
				`{"keyword":"url","value":"ftp://ftp.example/srv","node":"","value_truncated":false,"value_redacted":true}`,
				`{"keyword":"url@dev5n1","value":"…","node":"dev5n1","value_truncated":false,"value_redacted":true}`},
			absent: []string{"hunter2", "s3cr3t", "crypt:", "data.password"}},
		{name: "plain store URL", path: "system/store/local", endpoint: "/api/object/path/system/store/local/config",
			payload: `{"kind":"KeywordList","items":[{"object":"system/store/local","node":"","keyword":"DEFAULT.url","value":"/srv/plakar","evaluated_as":""}]}`,
			want:    []string{`{"keyword":"DEFAULT.url","value":"/srv/plakar","node":"","value_truncated":false}`}},
		{name: "credentials past the bound", path: "system/store/long", endpoint: "/api/object/path/system/store/long/config",
			payload: `{"kind":"KeywordList","items":[{"object":"system/store/long","node":"","keyword":"url","value":"s3://u:` + longPassword + `@s3.example/b","evaluated_as":""}]}`,
			want:    []string{`"value":"s3://s3.example/b"`}, absent: []string{"777"}},
		{name: "registry", path: "system/registry/hub", endpoint: "/api/object/path/system/registry/hub/config", omitted: 2,
			payload: `{"kind":"KeywordList","items":[
				{"object":"system/registry/hub","node":"","keyword":"data.password","value":"crypt:AAAA","evaluated_as":""},
				{"object":"system/registry/hub","node":"","keyword":"data.username","value":"crypt:BBBB","evaluated_as":""},
				{"object":"system/registry/hub","node":"","keyword":"server","value":"registry.example.com","evaluated_as":""}]}`,
			want: []string{`"value":"registry.example.com"`}, absent: []string{"crypt:", "value_redacted"}},
		{name: "array", path: "system/array/bay", endpoint: "/api/object/path/system/array/bay/config", omitted: 1,
			payload: `{"kind":"KeywordList","items":[{"object":"system/array/bay","node":"","keyword":"data.password","value":"crypt:AAAA","evaluated_as":""}]}`,
			absent:  []string{"crypt:"}},
		{name: "cluster", path: "cluster", endpoint: "/api/object/path/root/ccfg/cluster/config",
			payload: `{"kind":"KeywordList","items":[
				{"object":"cluster","node":"","keyword":"store#backup.url","value":"s3://AKIA:secret@s3.example/b","evaluated_as":""},
				{"object":"cluster","node":"","keyword":"store#backup.type","value":"plakar","evaluated_as":""},
				{"object":"cluster","node":"","keyword":"hb#1.url","value":"https://u:pw@hb.example","evaluated_as":""}]}`,
			want: []string{`{"keyword":"store#backup.url","value":"s3://s3.example/b","node":"","value_truncated":false,"value_redacted":true}`,
				`{"keyword":"store#backup.type","value":"plakar","node":"","value_truncated":false}`,
				`{"keyword":"hb#1.url","value":"https://hb.example","node":"","value_truncated":false,"value_redacted":true}`},
			absent: []string{"secret", "AKIA", "pw@"}},
		{name: "cluster DEFAULT and proxy", path: "cluster", endpoint: "/api/object/path/root/ccfg/cluster/config",
			payload: `{"kind":"KeywordList","items":[
				{"object":"cluster","node":"","keyword":"url","value":"s3://s3.example/inherited?key=k3y","evaluated_as":""},
				{"object":"cluster","node":"","keyword":"array#a.http_proxy","value":"http://user:pass@proxy:3128","evaluated_as":""},
				{"object":"cluster","node":"","keyword":"cluster.name","value":"dev5","evaluated_as":""}]}`,
			want: []string{`{"keyword":"url","value":"s3://s3.example/inherited","node":"","value_truncated":false,"value_redacted":true}`,
				`{"keyword":"array#a.http_proxy","value":"http://proxy:3128","node":"","value_truncated":false,"value_redacted":true}`,
				`{"keyword":"cluster.name","value":"dev5","node":"","value_truncated":false}`},
			absent: []string{"k3y", "pass"}},
		{name: "sec holding a store", path: "prod/sec/stores", endpoint: "/api/object/path/prod/sec/stores/config", omitted: 1,
			payload: `{"kind":"KeywordList","items":[
				{"object":"prod/sec/stores","node":"","keyword":"data.key","value":"crypt:AAAA","evaluated_as":""},
				{"object":"prod/sec/stores","node":"","keyword":"store#remote.url","value":"sftp://host/srv?k=s3cr3t","evaluated_as":""}]}`,
			want:   []string{`{"keyword":"store#remote.url","value":"sftp://host/srv","node":"","value_truncated":false,"value_redacted":true}`},
			absent: []string{"s3cr3t", "crypt:"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &recordingJSONGetter{t: t, path: test.endpoint, query: url.Values{"evaluate": {"false"}}, payload: test.payload}
			result, err := New(client).GetObjectConfig(context.Background(), GetObjectConfigOptions{Path: test.path})
			if err != nil {
				t.Fatal(err)
			}
			if result.DataKeysOmitted != test.omitted || (test.omitted > 0) != (result.DataKeysNote != "") {
				t.Errorf("omitted %d, note %q, want %d", result.DataKeysOmitted, result.DataKeysNote, test.omitted)
			}
			encoded, _ := json.Marshal(result)
			for _, want := range test.want {
				if !strings.Contains(string(encoded), want) {
					t.Errorf("missing %s: %.800s", want, encoded)
				}
			}
			for _, absent := range test.absent {
				if strings.Contains(string(encoded), absent) {
					t.Errorf("unexpected %s: %.800s", absent, encoded)
				}
			}
		})
	}
	for _, kind := range []string{"registry", "store", "array"} {
		getter := &recordingJSONGetter{t: t}
		if _, err := New(getter).GetObjectConfig(context.Background(), GetObjectConfigOptions{Path: "system/" + kind + "/x", Keywords: []string{"data.password"}}); err == nil || getter.calls != 0 {
			t.Errorf("%s: a data key asked: %v, %d calls", kind, err, getter.calls)
		}
	}
}

// The url of a store is a keyword of a store object, of its DEFAULT
// section, and of a store#<name> section of a cluster or node
// configuration, at any scope; no other keyword is.
func TestIsStoreURLKeyword(t *testing.T) {
	for _, test := range []struct {
		kind, keyword string
		want          bool
	}{
		{"store", "url", true}, {"store", "DEFAULT.url", true}, {"store", "url@dev5n1", true}, {"store", "URL", true},
		{"store", "type", false}, {"store", "data.url", false}, {"registry", "url", false}, {"svc", "url", false},
		{"ccfg", "store#backup.url", true}, {"", "store#backup.url@dev5n1", true}, {"", "STORE#b.URL", true},
		{"ccfg", "store#backup.type", false}, {"ccfg", "hb#1.url", false}, {"ccfg", "store.url", false},
		{"ccfg", "store#a.b.url", false}, {"svc", "store#backup.url", false}, {"svc", "url", false},
		{"ccfg", "url", true}, {"ccfg", "DEFAULT.url", true}, {"", "url@n1", true},
		{"sec", "store#remote.url", true}, {"sec", "url", true}, {"sec", "data.url", false}, {"cfg", "url", false},
	} {
		if got := isStoreURLKeyword(test.kind, test.keyword); got != test.want {
			t.Errorf("%s %s: got %v", test.kind, test.keyword, got)
		}
	}
}
