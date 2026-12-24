package core

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// The API 5.0.0 of om3 names in the singular the maps its answers hold:
// resource, instance, child, parent, subset, claim, charge, hold, arbitrator
// and peer. The daemons of the releases before answer them in the plural. The
// MCP reads both, and keeps the plural in what it gives.
var singularKeys = map[string]string{
	"resources":   "resource",
	"instances":   "instance",
	"children":    "child",
	"parents":     "parent",
	"subsets":     "subset",
	"claims":      "claim",
	"charges":     "charge",
	"holds":       "hold",
	"arbitrators": "arbitrator",
	"peers":       "peer",
}

// withPluralKeys gives the JSON object data with the singular key of each
// plural named renamed to the plural, when the plural is absent: the
// answer of a daemon of the API 5.0.0 read as the one of a daemon before.
func withPluralKeys(data []byte, plurals ...string) ([]byte, error) {
	found := false
	for _, plural := range plurals {
		if bytes.Contains(data, []byte(`"`+singularKeys[plural]+`"`)) {
			found = true
			break
		}
	}
	if !found {
		return data, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		// Not an object: decoded as it is, to fail as it would.
		return data, nil
	}
	changed := false
	for _, plural := range plurals {
		singular := singularKeys[plural]
		value, ok := fields[singular]
		if _, exists := fields[plural]; exists || !ok {
			continue
		}
		fields[plural] = value
		delete(fields, singular)
		changed = true
	}
	if !changed {
		return data, nil
	}
	renamed, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("rename the keys of the API 5.0.0: %w", err)
	}
	return renamed, nil
}

// pluralField gives the field of a projection named in the plural, or its
// singular when the plural is absent.
func pluralField(fields map[string]any, name string) (any, bool) {
	if value, ok := fields[name]; ok {
		return value, true
	}
	if singular, ok := singularKeys[name]; ok {
		value, ok := fields[singular]
		return value, ok
	}
	return nil, false
}
