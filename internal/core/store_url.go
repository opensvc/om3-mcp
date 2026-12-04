package core

import (
	"net/url"
	"regexp"
	"strings"
)

// storeURLScheme is the start of a URL a store reaches, as the plakar driver
// of om3 accepts it beside an absolute path.
var storeURLScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)

// storeURL is the URL of a store as the MCP gives it, and what it left out.
type storeURL struct {
	text       string
	userinfo   bool
	query      bool
	fragment   bool
	unreadable bool
}

// redactStoreURL gives where a store keeps its backups without the
// credentials its URL may hold. An absolute path is given as it is. A
// <scheme>:// URL is given without its user information, query and fragment.
// Anything else, which om3 refuses as the URL of a store, and a URL Go does
// not read are given by their scheme alone, if any: what follows may hold
// credentials. The text is not bounded.
func redactStoreURL(raw string) storeURL {
	switch {
	case raw == "" || strings.HasPrefix(raw, "/"):
		return storeURL{text: raw}
	case !storeURLScheme.MatchString(raw):
		return storeURL{text: "…", unreadable: true}
	}
	parsed, err := url.Parse(raw)
	// A <scheme>:// URL never parses as opaque: the check only guards
	// against a change of the cases above.
	if err != nil || parsed.Opaque != "" {
		scheme, _, _ := strings.Cut(raw, "://")
		return storeURL{text: scheme + "://…", unreadable: true}
	}
	result := storeURL{
		userinfo: parsed.User != nil,
		query:    parsed.RawQuery != "" || parsed.ForceQuery,
		fragment: parsed.Fragment != "" || strings.Contains(raw, "#"),
	}
	parsed.User = nil
	parsed.RawQuery, parsed.ForceQuery, parsed.Fragment, parsed.RawFragment = "", false, "", ""
	result.text = parsed.String()
	return result
}

// isStoreURLKeyword says whether a keyword of a configuration read is the
// URL of a store: url of a store object, of its DEFAULT section, or the url
// of a store#<name> section of the cluster configuration, kind ccfg, or of
// a node configuration, kind empty, at any scope.
func isStoreURLKeyword(kind, keyword string) bool {
	name, _, _ := strings.Cut(strings.ToLower(keyword), "@")
	switch kind {
	case "store":
		return name == "url" || name == "default.url"
	case "", "ccfg":
		section, found := strings.CutSuffix(name, ".url")
		return found && strings.HasPrefix(section, "store#") && !strings.Contains(section, ".")
	}
	return false
}
