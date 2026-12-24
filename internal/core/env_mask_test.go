package core

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

// The command lines are quoted as om3 v3.0.3 quotes them.
func TestMaskEnvValues(t *testing.T) {
	for in, want := range map[string]string{
		`-> exec /usr/bin/om a run --env T=clear --rid task#1`: `-> exec /usr/bin/om a run --env T=xxx --rid task#1`,
		`om run --env 'T=two words' --rid task#1`:              `om run --env T=xxx --rid task#1`,
		`om run --env 'T=it'\''s a "q"' --rid task#1`:          `om run --env T=xxx --rid task#1`,
		`om run --env T=a\$b\;c --rid task#1`:                  `om run --env T=xxx --rid task#1`,
		`om run --env T=\' --rid task#1`:                       `om run --env T=xxx --rid task#1`,
		`om run --env A=1 --env B=2`:                           `om run --env A=xxx --env B=xxx`,
		`om run --env=A=1 --env "B=2 3"`:                       `om run --env=A=xxx --env B=xxx`,
		`om run --env T= --rid task#1`:                         `om run --env T=xxx --rid task#1`,
		`om run --env T=a=b`:                                   `om run --env T=xxx`,
		"om run --env 'T=two\nlines' --rid task#1":             `om run --env T=xxx --rid task#1`,
		`om run --env 'T=cut in the mid`:                       `om run --env T=xxx`,
		`om run --env T=cut\`:                                  `om run --env T=xxx`,
		`om run --env T=xxx`:                                   `om run --env T=xxx`,
		"om run --env T=a\fb\rc --rid task#1":                  `om run --env T=xxx --rid task#1`,
		// The command line of a container engine, joined with no quoting.
		`/usr/bin/docker container run --name c -e A=clear -e B=two  clear words -e C= --label com.opensvc.id=y -e D=conf image cmd -e E=1`: `/usr/bin/docker container run --name c -e A=xxx -e B=xxx -e C=xxx --label com.opensvc.id=y -e D=conf image cmd -e E=1`,
		`/usr/bin/podman container run -e T=it's "clear`: `/usr/bin/podman container run -e T=xxx`,
		`grep -e A=b file`: `grep -e A=b file`,
		`/usr/bin/docker container run -e A=a --label b -e B=clear --label com.opensvc.id=1 image`: `/usr/bin/docker container run -e A=xxx --label b -e B=xxx --label com.opensvc.id=1 image`,
		// Masked by om itself, the text around left as it is.
		`>>> do run [om run --env A=xxx --env B=xxx] (origin daemon)`: `>>> do run [om run --env A=xxx --env B=xxx] (origin daemon)`,
		`'om run --env A=xxx': exit code 1, om run --env 'B=clear'`:   `'om run --env A=xxx': exit code 1, om run --env B=xxx`,
		`om run --env A=xxxclear --env A=xxx\'clear`:                  `om run --env A=xxx --env A=xxx`,
		`unknown flag: --env`: `unknown flag: --env`,
		`pass --env to set a variable, or --envfile A=b instead`: `pass --env to set a variable, or --envfile A=b instead`,
	} {
		if got := maskEnvValues(in); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}

// The journal of a run is read with the variables it was given, masked
// whatever their values hold.
func TestTheLogOfARunMasksTheVariablesGiven(t *testing.T) {
	env := []string{"TOKEN=a -b c", "MY_TOKEN=a -b cd", "EMPTY=", "ONE=1"}
	line := "/usr/bin/docker container run -e TOKEN=a -b c -e MY_TOKEN=a -b cd -e EMPTY= -e ONE=1 --label com.opensvc.id=1"
	entry, err := parseNodeLogEntry([]byte(`{"MESSAGE":"`+line+`"}`), "node-a", "", NodeLogIDs{}, env)
	if err != nil {
		t.Fatal(err)
	}
	if want := "/usr/bin/docker container run -e TOKEN=xxx -e MY_TOKEN=xxx -e EMPTY=xxx -e ONE=xxx --label com.opensvc.id=1"; entry.Message != want {
		t.Errorf("got %q", entry.Message)
	}
}

func TestLogsAndExecutionsMaskEnvValues(t *testing.T) {
	const line = `-> exec /usr/bin/om prod/svc/app instance run --env 'TOKEN=clear  value' --rid task#1`
	const masked = `--env TOKEN=xxx --rid task#1`
	ctx := context.Background()

	node, err := New(&instanceLogsClient{t: t, path: "/api/node/name/node-a/log",
		query:  url.Values{"follow": {"false"}, "lines": {"51"}},
		events: [][]byte{nodeLogEvent(t, line, "info", "6", "daemon/api")},
	}).GetNodeLogs(ctx, GetNodeLogsOptions{Node: "node-a"})
	if err != nil {
		t.Fatal(err)
	}
	if got := node.Entries[0].Message; !strings.HasSuffix(got, masked) {
		t.Errorf("node log %q", got)
	}

	entry, _, err := parseInstanceLogEntry([]byte(`{"MESSAGE":"om run --env 'TOKEN=clear value' --rid task#1"}`), "prod/svc/app", "node-a")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(entry.Message, masked) {
		t.Errorf("instance log %q", entry.Message)
	}

	failure := "exit status 1: " + line
	execution, _ := daemonExecutionOutput(daemonExecutionResponse{Command: line, Title: &failure, Error: &failure})
	for name, got := range map[string]string{"command": execution.Command, "title": *execution.Title, "error": *execution.Error} {
		if !strings.HasSuffix(got, masked) {
			t.Errorf("execution %s %q", name, got)
		}
	}
}
