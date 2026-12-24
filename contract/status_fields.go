//go:build ignore

// Lists the fields of the answer to GET /api/cluster/status, which the API of
// om3 describes as any JSON, from the Go type the daemon encodes. Each line is
// the path of a field, a * standing for a key of a map and [] for the items
// of a list, and its JSON type. It is run within the sources of om3, by
// om3_status_fields of lib.sh.
//
// The type is filled, then encoded, rather than read: several types of om3
// encode themselves otherwise than their fields say.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/opensvc/om3/v3/core/clusterdump"
)

// maxDepth is how many times a type is filled within itself, as a status
// holding the ones of the encapsulated nodes.
const maxDepth = 2

func main() {
	log.SetFlags(0)
	var data clusterdump.Data
	fill(reflect.ValueOf(&data).Elem(), map[reflect.Type]int{})
	// By its address, as the daemon does, for the types encoding themselves so.
	encoded, err := json.Marshal(&data)
	if err != nil {
		log.Fatalf("encode the status: %s", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		log.Fatalf("decode the status: %s", err)
	}
	fields := map[string]bool{}
	list("", decoded, fields)
	lines := make([]string, 0, len(fields))
	for field := range fields {
		lines = append(lines, field)
	}
	sort.Strings(lines)
	fmt.Println(strings.Join(lines, "\n"))
}

// fill gives v a value none of whose fields is empty, for omitempty to leave
// out none. A type that refuses the one it is given, as an IP address of one
// byte would, fails the encoding, and needs its own here.
func fill(v reflect.Value, within map[reflect.Type]int) {
	t := v.Type()
	if within[t] >= maxDepth {
		return
	}
	within[t]++
	defer func() { within[t]-- }()
	if t == reflect.TypeFor[net.IP]() {
		v.Set(reflect.ValueOf(net.IPv4(127, 0, 0, 1)))
		return
	}
	switch t.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(t.Elem()))
		fill(v.Elem(), within)
	case reflect.Struct:
		if t == reflect.TypeFor[time.Time]() {
			v.Set(reflect.ValueOf(time.Unix(1, 0)))
			return
		}
		for i := range t.NumField() {
			if v.Field(i).CanSet() {
				fill(v.Field(i), within)
			}
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(t, 1, 1))
		fill(v.Index(0), within)
	case reflect.Array:
		for i := range v.Len() {
			fill(v.Index(i), within)
		}
	case reflect.Map:
		key, value := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
		fill(key, within)
		if key.Kind() == reflect.String {
			key.SetString("*")
		}
		fill(value, within)
		v.Set(reflect.MakeMap(t))
		v.SetMapIndex(key, value)
	case reflect.String:
		v.SetString("*")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1.5)
	case reflect.Interface:
		if t.NumMethod() == 0 {
			v.Set(reflect.ValueOf(anyValue{}))
		}
	}
}

// anyValue is the value of a field of any type, encoded as anyMark.
type anyValue struct{}

const anyMark = "(any)"

func (anyValue) MarshalJSON() ([]byte, error) { return json.Marshal(anyMark) }

func list(path string, value any, fields map[string]bool) {
	kind := ""
	switch value := value.(type) {
	case map[string]any:
		for name, field := range value {
			list(strings.TrimPrefix(path+"."+name, "."), field, fields)
		}
		return
	case []any:
		for _, item := range value {
			list(path+"[]", item, fields)
		}
		return
	case json.Number:
		kind = "integer"
		if strings.ContainsAny(value.String(), ".eE") {
			kind = "number"
		}
	case string:
		kind = "string"
		if value == anyMark {
			kind = "any"
		}
	case bool:
		kind = "boolean"
	case nil:
		kind = "null"
	}
	fields[path+" "+kind] = true
}
