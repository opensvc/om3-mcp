package core

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

// The API of om3 describes the cluster status as any JSON.
// contract/cluster-status.txt lists its fields, as the Go types of the om3
// this MCP follows encode them, and contract/cluster-status-used.txt the ones
// the core reads, which the contract job of CI looks for in the om3 of the day.
const (
	contractStatus     = "../../contract/cluster-status.txt"
	contractStatusUsed = "../../contract/cluster-status-used.txt"
)

// olderStatusFields are the fields the core reads from the older daemons only.
var olderStatusFields = []string{
	// Moved to agent by v3.0.0-rc81.
	"cluster.node.*.status.agent string",
	"cluster.node.*.status.api number",
	"cluster.node.*.status.api_version string",
	"cluster.node.*.status.compat integer",
}

func TestTheClusterStatusHasTheFieldsRead(t *testing.T) {
	data, err := os.ReadFile(contractStatus)
	if err != nil {
		t.Fatal(err)
	}
	published := strings.Split(strings.TrimSpace(string(data)), "\n")
	sample, err := json.Marshal(sampleStatus(t, published))
	if err != nil {
		t.Fatal(err)
	}
	var decoded clusterStatusResponse
	if err := json.Unmarshal(sample, &decoded); err != nil {
		t.Fatalf("decode a status holding every field: %s", err)
	}
	read := statusFieldsRead(reflect.ValueOf(decoded), "")
	var used, missing []string
	for field, isDecoded := range read {
		name, ok := publishedStatusField(published, field)
		switch {
		case ok && isDecoded:
			used = append(used, name)
		case ok:
			t.Errorf("%s is published as %s, which the core does not decode", field, name)
		case !slices.Contains(olderStatusFields, field):
			missing = append(missing, field)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("fields the core reads, which contract/cluster-status.txt has not, or of another type:\n  %s", strings.Join(missing, "\n  "))
	}
	for _, field := range olderStatusFields {
		if _, ok := read[field]; !ok {
			t.Errorf("%s is not read any more", field)
		}
		if _, ok := publishedStatusField(published, field); ok {
			t.Errorf("%s is not of the older daemons only", field)
		}
	}
	sort.Strings(used)
	want := strings.Join(used, "\n") + "\n"
	if os.Getenv(updateRoutes) == "1" {
		if err := os.WriteFile(contractStatusUsed, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(contractStatusUsed)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("contract/cluster-status-used.txt is not the fields the core reads: run %s=1 go test ./internal/core/ and commit it", updateRoutes)
	}
}

// sampleStatus is a cluster status holding each published field, not empty.
func sampleStatus(t *testing.T, published []string) map[string]any {
	values := map[string]any{"string": "x", "integer": 1, "number": 1.5, "boolean": true, "any": "x"}
	status := map[string]any{}
	for _, field := range published {
		path, kind, _ := strings.Cut(field, " ")
		value, ok := values[kind]
		if !ok {
			t.Fatalf("%s: unexpected type", field)
		}
		names := strings.Split(path, ".")
		at := status
		for i, name := range names {
			name, isList := strings.CutSuffix(name, "[]")
			if i == len(names)-1 {
				if isList {
					at[name] = []any{value}
				} else {
					at[name] = value
				}
				break
			}
			if at[name] == nil {
				if item := map[string]any{}; isList {
					at[name] = []any{item}
				} else {
					at[name] = item
				}
			}
			if isList {
				at = at[name].([]any)[0].(map[string]any)
			} else {
				at = at[name].(map[string]any)
			}
		}
	}
	return status
}

// statusFieldsRead lists the fields of the type of a decoded sample, as
// contract/cluster-status.txt names them, and whether each was decoded.
func statusFieldsRead(v reflect.Value, path string) map[string]bool {
	t := v.Type()
	switch t.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return statusFieldsRead(reflect.Zero(t.Elem()), path)
		}
		return statusFieldsRead(v.Elem(), path)
	case reflect.Slice:
		if v.Len() == 0 {
			return statusFieldsRead(reflect.Zero(t.Elem()), path+"[]")
		}
		return statusFieldsRead(v.Index(0), path+"[]")
	case reflect.Map:
		item := v.MapIndex(reflect.ValueOf("*").Convert(t.Key()))
		if !item.IsValid() {
			item = reflect.Zero(t.Elem())
		}
		return statusFieldsRead(item, path+".*")
	case reflect.Struct:
		fields := map[string]bool{}
		for i := range t.NumField() {
			field := t.Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			at := strings.TrimPrefix(path+"."+name, ".")
			if name == "" && field.Anonymous {
				at = path
			} else if name == "" || name == "-" {
				panic(fmt.Sprintf("%s.%s has no JSON name", t, field.Name))
			}
			maps.Copy(fields, statusFieldsRead(v.Field(i), at))
		}
		return fields
	}
	kind := ""
	switch t.Kind() {
	case reflect.String:
		kind = "string"
		if t == reflect.TypeFor[json.Number]() {
			kind = "number"
		}
	case reflect.Bool:
		kind = "boolean"
	case reflect.Int, reflect.Int64, reflect.Uint64:
		kind = "integer"
	case reflect.Float64:
		kind = "number"
	default:
		panic(fmt.Sprintf("%s: unexpected type %s", path, t))
	}
	return map[string]bool{path + " " + kind: !v.IsZero()}
}

// publishedStatusField finds a field read among the published ones: by its
// name, or, for a map the core names in the plural, in the singular; an integer
// is read as a number too.
func publishedStatusField(published []string, field string) (string, bool) {
	path, kind, _ := strings.Cut(field, " ")
	names := strings.Split(path, ".")
	for i, name := range names {
		if singular, ok := singularKeys[name]; ok && i+1 < len(names) && names[i+1] == "*" {
			names[i] = singular
		}
	}
	kinds := []string{kind}
	if kind == "number" {
		kinds = append(kinds, "integer")
	}
	for _, path := range []string{path, strings.Join(names, ".")} {
		for _, kind := range kinds {
			if candidate := path + " " + kind; slices.Contains(published, candidate) {
				return candidate, true
			}
		}
	}
	return "", false
}
