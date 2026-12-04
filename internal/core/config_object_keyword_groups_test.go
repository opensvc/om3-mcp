package core

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// keywordDefinition is a definition of section, option, types and group.
func keywordDefinition(section, option, group string, types ...string) daemonObjectConfigKeywordDefinition {
	definition := validDaemonObjectConfigKeywordDefinition()
	definition.Section, definition.Option, definition.Group = section, option, group
	definition.Types = append([]string{}, types...)
	return definition
}

// keywordGroup is a group of driver and id at order, with no strategy.
func keywordGroup(driver, id string, order int) daemonObjectConfigKeywordGroup {
	return daemonObjectConfigKeywordGroup{ID: id, Driver: driver, Name: id, Text: "the " + id, Order: order, Strategies: []daemonObjectConfigKeywordStrategy{}}
}

func marshalKeywordResponseWithGroups(t *testing.T, items []daemonObjectConfigKeywordDefinition, groups []daemonObjectConfigKeywordGroup) string {
	t.Helper()
	if groups == nil {
		groups = []daemonObjectConfigKeywordGroup{}
	}
	payload, err := json.Marshal(daemonObjectConfigKeywordDefinitionList{Kind: "KeywordDefinitionList", Items: items, Groups: groups})
	if err != nil {
		t.Fatalf("marshal keyword definition response: %v", err)
	}
	return string(payload)
}

func listKeywordsOf(t *testing.T, payload string, limit int, cursor string) ObjectConfigKeywordDefinitionList {
	t.Helper()
	client := &recordingJSONGetter{t: t, path: "/api/object/path/example/svc/cache/config/keywords", query: url.Values{}, payload: payload}
	result, err := New(client).ListObjectConfigKeywords(context.Background(), ListObjectConfigKeywordsOptions{Path: "example/svc/cache", Limit: limit, Cursor: cursor})
	if err != nil {
		t.Fatalf("list object config keywords: %v", err)
	}
	return result
}

// A field a daemon does not know is absent, as from v3.0.0-rc48, which knows
// none; a daemon knowing it always sends it, and its false or empty value
// is given as it says it.
func TestListObjectConfigKeywordsLeavesOutWhatTheDaemonDoesNotKnow(t *testing.T) {
	base := `"section":"fs","scopable":false,"converter":"","text":"t","defaultText":"","example":"","default":"","defaultOption":"","candidates":[],"depends":[],"kind":[],"provisioning":false,"types":["ext4"],"aliases":[],"inherit":"leaf","since":"","deprecated":"","replacedBy":"","redactSecret":false,"recorded":false,"arithmetic":false,"required":false,"minimal":false`
	rc48 := `{"option":"mnt",` + base + `}`
	rc73 := `{"option":"user",` + base + `,"stopToChange":false,"provisioningRequired":false,"grant":"","grantDoc":"","grantAlways":false,"group":"mount"}`
	mount := `{"option":"dev",` + base + `,"stopToChange":true,"provisioningRequired":true,"grant":"root","grantDoc":"Requires the root grant.","grantAlways":true,"group":"mount","references":{"groups":["disk"],"shape":"rid"}}`

	old := listKeywordsOf(t, `{"kind":"KeywordDefinitionList","items":[`+rc48+`]}`, 10, "")
	encoded, err := json.Marshal(old)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, field := range []string{"stop_to_change", "provisioning_required", `"grant`, "group", "references"} {
		if strings.Contains(string(encoded), field) {
			t.Errorf("a v3.0.0-rc48 answer gives %s: %s", field, encoded)
		}
	}

	result := listKeywordsOf(t, `{"kind":"KeywordDefinitionList","items":[`+rc73+`,`+mount+`],"groups":[]}`, 10, "")
	encoded, err = json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(encoded), `"option":"user"`) || !strings.Contains(string(encoded), `"stop_to_change":false,"provisioning_required":false,"grant":"","grant_always":false,"group":"mount"}`) {
		t.Errorf("user = %s, want the false and empty values the daemon says, and no grant_doc", encoded)
	}
	if !strings.Contains(string(encoded), `"groups":[]`) {
		t.Errorf("result = %s, want the groups of a daemon publishing groups, none here", encoded)
	}
	dev := result.Definitions[0]
	if dev.Option != "dev" || dev.StopToChange == nil || !*dev.StopToChange || dev.ProvisioningRequired == nil || !*dev.ProvisioningRequired ||
		dev.Grant == nil || *dev.Grant != "root" || dev.GrantDoc != "Requires the root grant." || dev.GrantAlways == nil || !*dev.GrantAlways ||
		dev.References == nil || !reflect.DeepEqual(dev.References.Groups, []string{"disk"}) || dev.References.Shape != "rid" {
		t.Errorf("dev = %+v", dev)
	}
}

// A page gives the groups its definitions name, once each, sorted by order,
// driver and id, matched as the daemon matches them.
func TestListObjectConfigKeywordsGivesTheGroupsOfItsDefinitions(t *testing.T) {
	addressing := keywordGroup("ip.host", "addressing", 10)
	addressing.Required = true
	addressing.Strategies = []daemonObjectConfigKeywordStrategy{
		{ID: "static", Name: "Static address", Text: "a known address", Uses: []string{"name"}, Excludes: []string{"network", "addr"}, Requires: []string{"dev"}, RequiresUnless: []string{"network"}, When: []string{}},
		{ID: "ipam", Name: "Drawn address", Text: "from a network", Uses: []string{"network", "addr"}, Excludes: []string{"name"}, When: []string{}},
	}
	gateway := keywordDefinition("", "gateway", "routing")
	items := []daemonObjectConfigKeywordDefinition{
		keywordDefinition("ip", "name", "addressing", "host"),
		keywordDefinition("ip", "netmask", "addressing", "host"),
		keywordDefinition("volume", "access", "pool", ""),
		keywordDefinition("DEFAULT", "nodes", "nodes"),
		keywordDefinition("app", "check_timeout", "timeouts", "forking"),
		keywordDefinition("app", "comment", "identity"),
		keywordDefinition("container", "image", "image"),
		keywordDefinition("task", "image", "taskimage"),
		keywordDefinition("array", "username", "credentials", "hp3par", "symmetrix"),
		gateway,
	}
	groups := []daemonObjectConfigKeywordGroup{
		addressing, keywordGroup("ip.netns", "addressing", 10),
		keywordGroup("volume", "pool", 10), keywordGroup("", "nodes", 5),
		keywordGroup("", "timeouts", 90), keywordGroup("app.forking", "timeouts", 90),
		keywordGroup("", "identity", 2), keywordGroup("app.forking", "identity", 2),
		keywordGroup("container.docker", "image", 10), keywordGroup("", "image", 10),
		keywordGroup("task.docker", "taskimage", 10), keywordGroup("task.podman", "taskimage", 10),
		keywordGroup("", "unused", 1),
		keywordGroup("array.hp3par", "credentials", 30), keywordGroup("", "credentials", 30),
		keywordGroup("ip.host", "routing", 40), keywordGroup("ip.route", "routing", 40),
	}
	result := listKeywordsOf(t, marshalKeywordResponseWithGroups(t, items, groups), 20, "")
	var got []string
	for _, group := range result.Groups {
		got = append(got, group.Driver+"/"+group.ID)
	}
	want := []string{
		"/identity", "/nodes", "/image", "ip.host/addressing", "task.docker/taskimage", "task.podman/taskimage", "volume/pool",
		"/credentials", "array.hp3par/credentials", "ip.host/routing", "ip.route/routing", "app.forking/timeouts",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
	var strategies []ObjectConfigKeywordStrategy
	for _, group := range result.Groups {
		if group.ID == "addressing" {
			strategies = group.Strategies
		}
	}
	if len(strategies) != 2 || !reflect.DeepEqual(strategies[0].RequiresUnless, []string{"network"}) || !reflect.DeepEqual(strategies[0].Requires, []string{"dev"}) ||
		strategies[1].Requires == nil || strategies[1].RequiresUnless == nil {
		t.Errorf("strategies = %+v, want them, the requires a daemon leaves out empty", strategies)
	}
	if encoded, err := json.Marshal(strategies[0]); err != nil || !strings.Contains(string(encoded), `"requires_unless":["network"]`) {
		t.Errorf("strategy = %s", encoded)
	}
}

// A page gives the groups of its own definitions, the next page by the
// cursor giving again a group of its definitions given before.
func TestListObjectConfigKeywordsGivesTheGroupsOfEachPage(t *testing.T) {
	items := []daemonObjectConfigKeywordDefinition{
		keywordDefinition("ip", "a", "addressing", "host"), keywordDefinition("ip", "b", "addressing", "host"),
		keywordDefinition("ip", "c", "interface", "host"),
	}
	groups := []daemonObjectConfigKeywordGroup{keywordGroup("ip.host", "addressing", 10), keywordGroup("ip.host", "interface", 20)}
	payload := marshalKeywordResponseWithGroups(t, items, groups)
	first := listKeywordsOf(t, payload, 1, "")
	second := listKeywordsOf(t, payload, 2, first.NextCursor)
	if len(first.Groups) != 1 || first.Groups[0].ID != "addressing" {
		t.Errorf("first page groups = %+v", first.Groups)
	}
	if second.Count != 2 || len(second.Groups) != 2 || second.Groups[0].ID != "addressing" || second.Groups[1].ID != "interface" {
		t.Errorf("second page = %d definitions, groups %+v", second.Count, second.Groups)
	}
}

// The text of a group counts in the bound of a page once, whatever the
// definitions naming it.
func TestListObjectConfigKeywordsCountsAGroupOnceInThePageBudget(t *testing.T) {
	shared := keywordGroup("ip.host", "big", 10)
	shared.Text = strings.Repeat("x", maxObjectConfigKeywordTextRunes)
	var items []daemonObjectConfigKeywordDefinition
	var own []daemonObjectConfigKeywordGroup
	for index := range 5 {
		id := string(rune('a' + index))
		items = append(items, keywordDefinition("ip", id, "big", "host"))
		group := keywordGroup("ip.host", id, 10)
		group.Text = strings.Repeat("x", maxObjectConfigKeywordTextRunes)
		own = append(own, group)
	}
	result := listKeywordsOf(t, marshalKeywordResponseWithGroups(t, items, []daemonObjectConfigKeywordGroup{shared}), 100, "")
	if result.Count != 5 || result.Truncated || len(result.Groups) != 1 {
		t.Errorf("a group named by every definition: page of %d, truncated %v, %d groups", result.Count, result.Truncated, len(result.Groups))
	}
	for index := range items {
		items[index].Group = items[index].Option
	}
	result = listKeywordsOf(t, marshalKeywordResponseWithGroups(t, items, own), 100, "")
	if result.Count == 0 || result.Count >= 5 || !result.Truncated || len(result.Groups) != result.Count {
		t.Errorf("a group of its own per definition: page of %d, %d groups, truncated %v", result.Count, len(result.Groups), result.Truncated)
	}
}

// With a section, the MCP keeps the definitions of the option itself, the
// daemon asked the section alone: they keep their section, types and group.
func TestListObjectConfigKeywordsKeepsTheOptionOfASection(t *testing.T) {
	items := []daemonObjectConfigKeywordDefinition{keywordDefinition("ip", "gateway", "routing", "host"), keywordDefinition("ip", "name", "addressing", "host")}
	groups := []daemonObjectConfigKeywordGroup{keywordGroup("ip.host", "routing", 40), keywordGroup("ip.host", "addressing", 10)}
	client := &recordingJSONGetter{
		t: t, path: "/api/object/path/example/svc/cache/config/keywords", query: url.Values{"section": {"ip#1"}},
		payload: marshalKeywordResponseWithGroups(t, items, groups),
	}
	result, err := New(client).ListObjectConfigKeywords(context.Background(), ListObjectConfigKeywordsOptions{Path: "example/svc/cache", Section: "ip#1", Option: "gateway"})
	if err != nil {
		t.Fatalf("list keywords: %v", err)
	}
	if result.Filters.Option != "gateway" || result.Total != 1 || result.Definitions[0].Section != "ip" || len(result.Groups) != 1 || result.Groups[0].Driver != "ip.host" {
		t.Errorf("result = %+v", result)
	}
}

func TestListObjectConfigKeywordsRejectsMalformedGroups(t *testing.T) {
	item := keywordDefinition("ip", "name", "addressing", "host")
	noID := keywordGroup("ip.host", "", 10)
	longText := keywordGroup("ip.host", "addressing", 10)
	longText.Text = strings.Repeat("x", maxObjectConfigKeywordTextRunes+1)
	tooMany := keywordGroup("ip.host", "addressing", 10)
	for range maxObjectConfigKeywordStrategies + 1 {
		tooMany.Strategies = append(tooMany.Strategies, daemonObjectConfigKeywordStrategy{ID: "s", Uses: []string{}, Excludes: []string{}, When: []string{}})
	}
	strategyNoID := keywordGroup("ip.host", "addressing", 10)
	strategyNoID.Strategies = []daemonObjectConfigKeywordStrategy{{Name: "nameless", Uses: []string{}, Excludes: []string{}, When: []string{}}}
	nullUses := keywordGroup("ip.host", "addressing", 10)
	nullUses.Strategies = []daemonObjectConfigKeywordStrategy{{ID: "s", Excludes: []string{}, When: []string{}}}
	longName := keywordGroup("ip.host", "addressing", 10)
	longName.Strategies = []daemonObjectConfigKeywordStrategy{{ID: "s", Name: strings.Repeat("x", maxObjectConfigKeywordFieldRunes+1), Uses: []string{}, Excludes: []string{}, When: []string{}}}
	badShape := item
	badShape.References = &daemonObjectConfigKeywordReferences{Shape: "rid\n"}
	tests := map[string]string{
		"group of no id":      marshalKeywordResponseWithGroups(t, []daemonObjectConfigKeywordDefinition{item}, []daemonObjectConfigKeywordGroup{noID}),
		"long group text":     marshalKeywordResponseWithGroups(t, []daemonObjectConfigKeywordDefinition{item}, []daemonObjectConfigKeywordGroup{longText}),
		"too many strategies": marshalKeywordResponseWithGroups(t, []daemonObjectConfigKeywordDefinition{item}, []daemonObjectConfigKeywordGroup{tooMany}),
		"strategy of no id":   marshalKeywordResponseWithGroups(t, []daemonObjectConfigKeywordDefinition{item}, []daemonObjectConfigKeywordGroup{strategyNoID}),
		"null uses":           marshalKeywordResponseWithGroups(t, []daemonObjectConfigKeywordDefinition{item}, []daemonObjectConfigKeywordGroup{nullUses}),
		"long strategy name":  marshalKeywordResponseWithGroups(t, []daemonObjectConfigKeywordDefinition{item}, []daemonObjectConfigKeywordGroup{longName}),
		"references shape":    marshalKeywordResponseWithGroups(t, []daemonObjectConfigKeywordDefinition{badShape}, nil),
	}
	for name, payload := range tests {
		t.Run(name, func(t *testing.T) {
			client := &recordingJSONGetter{t: t, path: "/api/object/path/example/svc/cache/config/keywords", query: url.Values{}, payload: payload}
			if _, err := New(client).ListObjectConfigKeywords(context.Background(), ListObjectConfigKeywordsOptions{Path: "example/svc/cache"}); err == nil {
				t.Fatal("expected malformed daemon response error")
			}
		})
	}
}

// keywordGroupsOm3 holds, for paths of filters of the catalogs, keywords the
// daemon answers and the groups it gives each one alone
// (object.KeywordGroups), generated by the code of om3 itself, every kind of
// match represented: testdata/keyword_groups_om3.json says how.
type keywordGroupsOm3 struct {
	Om3   string `json:"om3"`
	Cases []struct {
		Name   string                                `json:"name"`
		Items  []daemonObjectConfigKeywordDefinition `json:"items"`
		Groups []daemonObjectConfigKeywordGroup      `json:"groups"`
		Truth  [][]string                            `json:"truth"`
	} `json:"cases"`
}

// The groups the MCP matches a definition to are those om3 gives it.
func TestKeywordDefinitionGroupsAreThoseOfOm3(t *testing.T) {
	raw, err := os.ReadFile("testdata/keyword_groups_om3.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture keywordGroupsOm3
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, c := range fixture.Cases {
		var groups []ObjectConfigKeywordGroup
		for _, raw := range c.Groups {
			group, err := projectObjectConfigKeywordGroup(raw)
			if err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
			groups = append(groups, group)
		}
		for index, raw := range c.Items {
			definition, err := projectObjectConfigKeywordDefinition(raw)
			if err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
			var got []string
			for _, group := range keywordDefinitionGroups(definition, groups) {
				got = append(got, group.Driver+"/"+group.ID)
			}
			want := slices.Clone(c.Truth[index])
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s: %q.%s, types %q, group %s: %v, om3 gives %v", c.Name, definition.Section, definition.Option, definition.Types, definition.Group, got, want)
			}
			checked++
		}
	}
	if checked < 20 {
		t.Errorf("%d definitions checked", checked)
	}
}
