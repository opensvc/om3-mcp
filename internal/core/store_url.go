package core

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"
	"unicode"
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

// urlUserinfo is the user information of a URL, after its <scheme>://, up to
// its last @ before a path, a query, a fragment or a space.
var urlUserinfo = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^\s/?#]*@`)

// redactURLUserinfo gives text without the user information of the URLs it
// holds, a user and maybe a password or a token, and the number of URLs it
// changed. It is the net of every configuration text the MCP gives, for the
// keywords whose URL the daemon does not redact, as a proxy, and comments.
func redactURLUserinfo(text string) (string, int) {
	count := len(urlUserinfo.FindAllStringIndex(text, -1))
	if count == 0 {
		return text, 0
	}
	return urlUserinfo.ReplaceAllString(text, "${1}"), count
}

// isStoreURLKeyword says whether a keyword of a configuration read is the
// URL of a store, at any scope: url of a store object, or of its DEFAULT
// section; and in the configuration of the cluster, kind ccfg, of a node,
// kind empty, or of a sec, the url of a store#<name> section, and the one of
// the DEFAULT section, which a store#<name> section without one inherits.
func isStoreURLKeyword(kind, keyword string) bool {
	name, _, _ := strings.Cut(strings.ToLower(keyword), "@")
	switch kind {
	case "store":
		return name == "url" || name == "default.url"
	case "", "ccfg", "sec":
		if name == "url" || name == "default.url" {
			return true
		}
		section, found := strings.CutSuffix(name, ".url")
		return found && strings.HasPrefix(section, "store#") && !strings.Contains(section, ".")
	}
	return false
}

// bomUTF8 is the byte order mark om3 skips at the start of a configuration
// file, and writes back.
var bomUTF8 = []byte("\xef\xbb\xbf")

// redactConfigFile gives a configuration file, of an object of kind or of a
// node or the cluster, kind empty, without the credentials of its URLs, and
// the number of URLs it changed: the url of each store, as
// redactStoreURLsInConfigFile does, then the user information of every URL,
// comments included, as redactURLUserinfo does.
func redactConfigFile(kind string, payload []byte) ([]byte, int) {
	redacted, stores := redactStoreURLsInConfigFile(kind, payload)
	text, others := redactURLUserinfo(string(redacted))
	return []byte(text), stores + others
}

// redactStoreURLsInConfigFile gives a configuration file, of an object of
// kind or of a node or the cluster, kind empty, with the url of each store
// redacted as redactStoreURL does, and the number of values it changed: the
// url of a store object, in its DEFAULT section; in the configuration of a
// node, of the cluster or of a sec, the url of a store#<name> section, and
// the one of the DEFAULT section, which such a section inherits.
//
// The file is read as the ini package of om3 reads it: a byte order mark, a
// section header, a key, and its value with the lines it goes on with,
// through a trailing backslash, an indentation, or a """ or ` quote closed
// on a later line. The lines a value goes on with are never read as a
// section or a key. A url holding credentials is replaced whole, on its key
// line, with the spacing and the line ending of the file, and quoted when an
// indented line follows, so that the file reads as before; one with none, as
// a path continued through a backslash, is kept as written, as are the
// comments, which redactURLUserinfo covers.
func redactStoreURLsInConfigFile(kind string, payload []byte) ([]byte, int) {
	if kind != "" && kind != "sec" && kind != "store" {
		return payload, 0
	}
	var out bytes.Buffer
	out.Grow(len(payload))
	if bytes.HasPrefix(payload, bomUTF8) {
		out.Write(bomUTF8)
		payload = payload[len(bomUTF8):]
	}
	lines := bytes.SplitAfter(payload, []byte("\n"))
	section := "default"
	count := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := bytes.TrimLeftFunc(line, unicode.IsSpace)
		switch {
		case len(trimmed) == 0 || trimmed[0] == '#' || trimmed[0] == ';':
			out.Write(line)
			continue
		case trimmed[0] == '[':
			if end := bytes.LastIndexByte(trimmed, ']'); end > 0 {
				section = strings.ToLower(string(trimmed[1:end]))
			}
			out.Write(line)
			continue
		}
		name, offset, found := configKeyOf(string(trimmed))
		if !found {
			out.Write(line)
			continue
		}
		rest := trimmed[offset:]
		value, spanned := configValueOf(rest, lines[i+1:])
		name, _, _ = strings.Cut(strings.ToLower(name), "@")
		storeSection := kind == "store" && section == "default" ||
			kind != "store" && (section == "default" || strings.HasPrefix(section, "store#"))
		var location storeURL
		if storeSection && name == "url" {
			location = redactStoreURL(value)
		}
		if !location.userinfo && !location.query && !location.fragment && !location.unreadable {
			for _, kept := range lines[i : i+1+spanned] {
				out.Write(kept)
			}
			i += spanned
			continue
		}
		count++
		out.Write(line[:len(line)-len(rest)])
		spacing := rest[:len(rest)-len(bytes.TrimLeft(rest, " \t"))]
		if len(spacing) == 0 && spanned > 0 && len(bytes.TrimSpace(rest)) == 0 {
			spacing = []byte(" ")
		}
		out.Write(spacing)
		text := location.text
		if next := i + spanned + 1; next < len(lines) && len(lines[next]) > 0 && (lines[next][0] == ' ' || lines[next][0] == '\t' || lines[next][0] == '\f') {
			text = quotedConfigValue(text)
		}
		out.WriteString(text)
		last := lines[i+spanned]
		switch {
		case bytes.HasSuffix(last, []byte("\r\n")):
			out.WriteString("\r\n")
		case bytes.HasSuffix(last, []byte("\n")):
			out.WriteByte('\n')
		}
		i += spanned
	}
	return out.Bytes(), count
}

// quotedConfigValue quotes a value with a quote it does not hold, so that om3
// reads it whole and goes on with no indented line after it; a value holding
// both quotes is given as it is.
func quotedConfigValue(value string) string {
	for _, quote := range []string{"'", `"`} {
		if !strings.Contains(value, quote) {
			return quote + value + quote
		}
	}
	return value
}

// configKeyOf reads the key of a key line, the line without its
// indentation, as om3 does: up to its first = or :, or quoted with ", """
// or ` to hold one. It gives the key and the offset of its value.
func configKeyOf(line string) (string, int, bool) {
	quote := ""
	switch {
	case strings.HasPrefix(line, `"""`) && len(line) > 6:
		quote = `"""`
	case line[0] == '"' || line[0] == '`':
		quote = line[:1]
	}
	if quote == "" {
		end := strings.IndexAny(line, "=:")
		if end <= 0 {
			return "", 0, false
		}
		return strings.TrimSpace(line[:end]), end + 1, true
	}
	closing := strings.Index(line[len(quote):], quote)
	if closing < 0 {
		return "", 0, false
	}
	closing += len(quote)
	delimiter := strings.IndexAny(line[closing+len(quote):], "=:")
	if delimiter < 0 {
		return "", 0, false
	}
	return strings.TrimSpace(line[len(quote):closing]), closing + len(quote) + delimiter + 1, true
}

// configValueOf reads a value as om3 does, rest being its key line after the
// delimiter, and next the lines after it, and gives the value and the number
// of lines of next it goes on with.
func configValueOf(rest []byte, next [][]byte) (string, int) {
	line := string(bytes.TrimLeftFunc(rest, unicode.IsSpace))
	if line == "" {
		if bytes.HasSuffix(rest, []byte("\n")) {
			return indentedLinesOf("", next)
		}
		return "", 0
	}
	quote := ""
	if strings.HasPrefix(line, `"""`) && len(line) > 3 {
		quote = `"""`
	} else if line[0] == '`' {
		quote = "`"
	}
	if quote != "" {
		if end := strings.LastIndex(line[len(quote):], quote); end >= 0 {
			return line[len(quote) : len(quote)+end], 0
		}
		var value strings.Builder
		value.WriteString(line[len(quote):])
		for n, following := range next {
			if end := bytes.LastIndex(following, []byte(quote)); end >= 0 {
				value.Write(following[:end])
				return value.String(), n + 1
			}
			value.Write(following)
		}
		return value.String(), len(next)
	}
	continued := line[len(line)-1] == '\n'
	end := len(strings.TrimRightFunc(line, unicode.IsSpace))
	if end > 0 && line[end-1] == '\\' {
		var value strings.Builder
		value.WriteString(line[:end-1])
		n := 0
		for n < len(next) {
			following := bytes.TrimSpace(next[n])
			n++
			if len(following) == 0 {
				break
			}
			if following[len(following)-1] != '\\' {
				value.Write(following)
				break
			}
			value.Write(following[:len(following)-1])
		}
		return value.String(), n
	}
	comment := strings.Index(line[:end], " #")
	if comment < 0 {
		comment = strings.Index(line[:end], " ;")
	}
	if comment >= 0 {
		end = len(strings.TrimRightFunc(line[:comment], unicode.IsSpace))
	}
	value := line[:end]
	for _, quote := range []byte{'\'', '"'} {
		if len(value) >= 2 && value[0] == quote && value[len(value)-1] == quote && strings.IndexByte(value[1:], quote) == len(value)-2 {
			return value[1 : len(value)-1], 0
		}
	}
	if continued {
		return indentedLinesOf(value, next)
	}
	return value, 0
}

// indentedLinesOf appends to value the lines of next starting with a space,
// a tab or a form feed, as om3 continues a value, and gives their number.
func indentedLinesOf(value string, next [][]byte) (string, int) {
	var all strings.Builder
	all.WriteString(value)
	n := 0
	for n < len(next) && len(next[n]) > 0 && (next[n][0] == ' ' || next[n][0] == '\t' || next[n][0] == '\f') {
		all.WriteByte('\n')
		all.Write(bytes.TrimSuffix(next[n], []byte("\n")))
		n++
	}
	return all.String(), n
}
