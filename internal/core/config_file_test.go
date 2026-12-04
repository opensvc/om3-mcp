package core

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

type configFileClient struct {
	t       *testing.T
	path    string
	query   url.Values
	payload []byte
	err     error
	calls   int
}

func (f *configFileClient) GetJSON(_ context.Context, path string, _ url.Values, _ any) error {
	recordRoute("GET", path)
	f.t.Helper()
	f.t.Fatal("unexpected JSON request")
	return nil
}

func (f *configFileClient) GetFile(_ context.Context, path string, query url.Values) ([]byte, error) {
	recordRoute("GET", path)
	f.t.Helper()
	f.calls++
	if path != f.path {
		f.t.Errorf("got path %q, want %q", path, f.path)
	}
	if query.Encode() != f.query.Encode() {
		f.t.Errorf("got query %q, want %q", query.Encode(), f.query.Encode())
	}
	return f.payload, f.err
}

func TestGetClusterConfigRequestsRedaction(t *testing.T) {
	payload := []byte("[cluster]\nname = prod\nsecret = ********\n")
	client := &configFileClient{
		t: t, path: "/api/cluster/config/file",
		query: url.Values{"redact-secrets": {"true"}}, payload: payload,
	}
	result, err := New(client).GetClusterConfig(context.Background())
	if err != nil {
		t.Fatalf("get cluster config: %v", err)
	}
	if result.Content != string(payload) || result.SizeBytes != len(payload) || result.ReturnedBytes != len(payload) || result.Truncated || !result.RedactionRequested {
		t.Fatalf("unexpected cluster config: %+v", result)
	}
}

func TestGetNodeConfigRequestsRedaction(t *testing.T) {
	payload := []byte("[node]\nsshkey = ********\n")
	client := &configFileClient{
		t: t, path: "/api/node/name/node-a/config/file",
		query: url.Values{"redact-secrets": {"true"}}, payload: payload,
	}
	result, err := New(client).GetNodeConfig(context.Background(), "node-a")
	if err != nil {
		t.Fatalf("get node config: %v", err)
	}
	if result.Node != "node-a" || result.Content != string(payload) || result.SizeBytes != len(payload) || result.ReturnedBytes != len(payload) || result.Truncated || !result.RedactionRequested {
		t.Fatalf("unexpected node config: %+v", result)
	}
}

func TestGetConfigBoundsUTF8Content(t *testing.T) {
	payload := []byte(strings.Repeat("x", maxConfigFileOutputBytes-1) + "é" + "tail")
	client := &configFileClient{
		t: t, path: "/api/cluster/config/file",
		query: url.Values{"redact-secrets": {"true"}}, payload: payload,
	}
	result, err := New(client).GetClusterConfig(context.Background())
	if err != nil {
		t.Fatalf("get cluster config: %v", err)
	}
	if !result.Truncated || result.SizeBytes != len(payload) || result.ReturnedBytes != maxConfigFileOutputBytes-1 {
		t.Fatalf("unexpected bounds: %+v", result)
	}
	if result.Content != strings.Repeat("x", maxConfigFileOutputBytes-1) {
		t.Fatal("truncated content does not end at the UTF-8 boundary")
	}
}

func TestGetConfigRejectsInvalidUTF8(t *testing.T) {
	client := &configFileClient{
		t: t, path: "/api/cluster/config/file",
		query: url.Values{"redact-secrets": {"true"}}, payload: []byte{0xff},
	}
	if _, err := New(client).GetClusterConfig(context.Background()); err == nil || !strings.Contains(err.Error(), "not valid UTF-8") {
		t.Fatalf("got error %v, want invalid UTF-8 error", err)
	}
}

func TestGetNodeConfigRejectsInvalidNodeBeforeDaemonCall(t *testing.T) {
	for _, node := range []string{"", "_", " node-a", "node/a", strings.Repeat("x", 256)} {
		client := &configFileClient{t: t}
		if _, err := New(client).GetNodeConfig(context.Background(), node); err == nil {
			t.Errorf("node %q succeeded", node)
		}
		if client.calls != 0 {
			t.Errorf("node %q made %d daemon calls", node, client.calls)
		}
	}
}

func TestGetConfigPropagatesDaemonError(t *testing.T) {
	client := &configFileClient{
		t: t, path: "/api/cluster/config/file",
		query: url.Values{"redact-secrets": {"true"}}, err: fmt.Errorf("forbidden"),
	}
	if _, err := New(client).GetClusterConfig(context.Background()); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("got error %v, want daemon error", err)
	}
}

// The URLs of a configuration file are given without their credentials: the
// url of a store, read as om3 reads the file, the values continued on later
// lines and the lines continuing a value never read as a section or a key;
// and the user information of every other URL, comments included.
func TestRedactConfigFile(t *testing.T) {
	const bom = "\xef\xbb\xbf"
	for _, test := range []struct {
		name, kind, in, want string
		count                int
	}{
		{name: "cluster store and heartbeat", in: "[cluster]\nname = dev5\n\n# the backups\n[store#backup]\ntype = plakar\nurl = s3://AKIA:secret@s3.example/b?key=k3y#f\n\n[hb#1]\nurl = https://u:pw@hb.example\n",
			want: "[cluster]\nname = dev5\n\n# the backups\n[store#backup]\ntype = plakar\nurl = s3://s3.example/b\n\n[hb#1]\nurl = https://hb.example\n", count: 2},
		{name: "plain URL kept with its comment", in: "[store#local]\nurl = /srv/plakar ; local\nurl@n2 = sftp://host/srv\n", want: "[store#local]\nurl = /srv/plakar ; local\nurl@n2 = sftp://host/srv\n"},
		{name: "scoped, upper case, colon", in: "[Store#B]\nURL@n1: sftp://u:p@host/srv\n", want: "[Store#B]\nURL@n1: sftp://host/srv\n", count: 1},
		{name: "quoted key and value", in: "[store#b]\n\"url\" = 'sftp://host/srv?k=v'\n", want: "[store#b]\n\"url\" = sftp://host/srv\n", count: 1},
		{name: "triple quoted key", in: "[store#b]\n\"\"\"url\"\"\" = s3://h/b?k=v\n", want: "[store#b]\n\"\"\"url\"\"\" = s3://h/b\n", count: 1},
		{name: "backtick value", in: "[store#b]\nurl = `s3://AKIA:secret@s3.example/b?k=v`\n", want: "[store#b]\nurl = s3://s3.example/b\n", count: 1},
		{name: "inline comment dropped with the credentials", in: "[store#b]\nurl = sftp://host/srv?k=v #p\n", want: "[store#b]\nurl = sftp://host/srv\n", count: 1},
		{name: "spacing kept", in: "[store#b]\nurl=sftp://host/srv?k=v\nurl@n1 :\ts3://h/b?k=v\n", want: "[store#b]\nurl=sftp://host/srv\nurl@n1 :\ts3://h/b\n", count: 2},
		{name: "comments by the net", in: "[store#b]\n; url = sftp://u:p@host/srv\n  # url = x\nurl = /srv ; was s3://AK:SEC@h/b\n", want: "[store#b]\n; url = sftp://host/srv\n  # url = x\nurl = /srv ; was s3://h/b\n", count: 2},
		{name: "a proxy by the net", in: "[array#a]\nhttp_proxy = http://user:pass@proxy:3128\nhttps_proxy = http://tok@en@proxy:3128/x\n", want: "[array#a]\nhttp_proxy = http://proxy:3128\nhttps_proxy = http://proxy:3128/x\n", count: 2},
		{name: "a comment is not continued", in: "[store#b]\n; note = x\n  url = s3://h/b?k=v\n", want: "[store#b]\n; note = x\n  url = s3://h/b\n", count: 1},
		{name: "a plain URL continued kept", in: "[store#b]\nurl = /srv/a\\\n  b\ntype = plakar\n", want: "[store#b]\nurl = /srv/a\\\n  b\ntype = plakar\n"},
		{name: "scp-like", in: "[store#b]\nurl = backup:hunter2@sftp.example:/srv\n", want: "[store#b]\nurl = …\n", count: 1},
		{name: "backslash continuation", in: "[store#b]\nurl = s3://AKIA:sec\\\n  ret@s3.example/b\ntype = plakar\n", want: "[store#b]\nurl = s3://s3.example/b\ntype = plakar\n", count: 1},
		{name: "backslash continuation over a header", in: "[store#b]\nurl = s3://h/b?k=v\\\n[other]\nurl = s3://h/c?k=v\n", want: "[store#b]\nurl = s3://h/b\nurl = s3://h/c\n", count: 2},
		{name: "backslash continuation stopped by an empty line", in: "[store#b]\nurl = /srv/a\\\n\nurl@n1 = s3://h/b?k=v\n", want: "[store#b]\nurl = /srv/a\\\n\nurl@n1 = s3://h/b\n", count: 1},
		{name: "indented continuation", in: "[store#b]\nurl = s3://s3.example/b\n  ?secret=x\ntype = plakar\n", want: "[store#b]\nurl = s3://…\ntype = plakar\n", count: 1},
		{name: "value on the next line", in: "[store#b]\nurl =\n    s3://AKIA:secret@s3.example/b\n", want: "[store#b]\nurl = …\n", count: 1},
		{name: "triple quoted", in: "[store#b]\nurl = \"\"\"s3://h/b?k\n=v\"\"\"\ntype = plakar\n", want: "[store#b]\nurl = s3://…\ntype = plakar\n", count: 1},
		{name: "a continuation is no section", in: "[store#b]\ncomment = a\n  [other]\nurl = s3://h/b?k=v\n", want: "[store#b]\ncomment = a\n  [other]\nurl = s3://h/b\n", count: 1},
		{name: "a quoted value is not continued", in: "[store#b]\ntype = 'plakar'\n  url = s3://h/b?k=v\n", want: "[store#b]\ntype = 'plakar'\n  url = s3://h/b\n", count: 1},
		{name: "quoted again before an indented line", in: "[store#b]\nurl = 'sftp://host/srv?k=v'\n  type = plakar\n", want: "[store#b]\nurl = 'sftp://host/srv'\n  type = plakar\n", count: 1},
		{name: "CRLF kept, no final newline", in: "[store#b]\r\nurl = s3://h/b?k=v\r\ntype = plakar", want: "[store#b]\r\nurl = s3://h/b\r\ntype = plakar", count: 1},
		{name: "empty value at the end", in: "[store#b]\nurl =", want: "[store#b]\nurl ="},
		{name: "two stores", in: "[store#a]\nurl = s3://h/a?k=v\n[store#b]\nurl = s3://h/b?k=v\n", want: "[store#a]\nurl = s3://h/a\n[store#b]\nurl = s3://h/b\n", count: 2},
		{name: "DEFAULT inherited", in: "url = s3://h/top?k=v\n[DEFAULT]\nurl = s3://h/b?k=v\n[store#x]\ntype = plakar\n", want: "url = s3://h/top\n[DEFAULT]\nurl = s3://h/b\n[store#x]\ntype = plakar\n", count: 2},
		{name: "byte order mark", in: bom + "[store#b]\nurl = s3://h/b?k=v\n", want: bom + "[store#b]\nurl = s3://h/b\n", count: 1},
		{name: "store object", kind: "store", in: "url = sftp://host/srv?k=v\n[DEFAULT]\nid = x\nurl@n1 = s3://AKIA:secret@s3.example/b\n[data]\nk = ********\n",
			want: "url = sftp://host/srv\n[DEFAULT]\nid = x\nurl@n1 = s3://s3.example/b\n[data]\nk = ********\n", count: 2},
		{name: "store object, lower case and byte order mark", kind: "store", in: bom + "url = s3://h/b?k=v\n[default]\nurl@n1 = s3://h/c?k=v\n", want: bom + "url = s3://h/b\n[default]\nurl@n1 = s3://h/c\n", count: 2},
		{name: "store object, other section", kind: "store", in: "[other]\nurl = sftp://host/srv?k=v\n", want: "[other]\nurl = sftp://host/srv?k=v\n"},
		{name: "sec", kind: "sec", in: "[DEFAULT]\nurl = s3://h/d?k=v\n[store#remote]\nurl = sftp://host/srv?k=v\n[data]\nk = ********\n", want: "[DEFAULT]\nurl = s3://h/d\n[store#remote]\nurl = sftp://host/srv\n[data]\nk = ********\n", count: 2},
		{name: "other kind by the net only", kind: "svc", in: "[store#b]\nurl = sftp://u:p@host/srv?k=v\n", want: "[store#b]\nurl = sftp://host/srv?k=v\n", count: 1},
	} {
		got, count := redactConfigFile(test.kind, []byte(test.in))
		if string(got) != test.want || count != test.count {
			t.Errorf("%s: got %q, %d, want %q, %d", test.name, got, count, test.want, test.count)
		}
	}
}

// The cluster and node configurations give the url of a store redacted
// before they are bounded, and count it.
func TestGetConfigRedactsTheURLOfAStore(t *testing.T) {
	payload := []byte("[store#backup]\nurl = s3://AKIA:" + strings.Repeat("7", 70000) + "@s3.example/b\n")
	client := &configFileClient{t: t, path: "/api/cluster/config/file", query: url.Values{"redact-secrets": {"true"}}, payload: payload}
	result, err := New(client).GetClusterConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := "[store#backup]\nurl = s3://s3.example/b\n"
	if result.Content != want || result.URLsRedacted != 1 || result.Truncated || result.SizeBytes != len(want) {
		t.Fatalf("cluster: %+v", result)
	}
	client = &configFileClient{t: t, path: "/api/node/name/node-a/config/file", query: url.Values{"redact-secrets": {"true"}}, payload: []byte("[store#b]\nurl = sftp://u:p@host/srv\n[array#a]\nhttp_proxy = http://u:p@proxy:3128\n")}
	node, err := New(client).GetNodeConfig(context.Background(), "node-a")
	if err != nil || node.Content != "[store#b]\nurl = sftp://host/srv\n[array#a]\nhttp_proxy = http://proxy:3128\n" || node.URLsRedacted != 2 {
		t.Fatalf("node: %+v %v", node, err)
	}
}
