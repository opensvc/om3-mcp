package core

import (
	"regexp"
	"strings"
)

// envFlag is an --env flag of a command line and its value, one word as
// go-shellquote, which om3 logs its commands with, quotes it. A quote left
// open, by a line cut, runs to the end of the text.
var envFlag = regexp.MustCompile(`(?s)((?:^|\s)--env(?:=|\s+))((?:'[^']*(?:'|$)|"(?:\\.|[^"\\])*(?:"|\\?$)|\\(?:.|$)|[^\s'"\\])+)`)

var shellQuoting = strings.NewReplacer(`'`, "", `"`, "", `\`, "")

// maskEnvValues masks the values of the --env NAME=value flags of a text, as
// --env NAME=xxx, the way om masks them in its own logs. The daemon logs and
// keeps the command line of a task run asked through its API with the values
// in clear. It takes the text as the daemon gives it, before it is cut or its
// spaces are changed.
func maskEnvValues(text string) string {
	if !strings.Contains(text, "--env") {
		return text
	}
	return envFlag.ReplaceAllStringFunc(text, func(match string) string {
		parts := envFlag.FindStringSubmatch(match)
		name, _, assigned := strings.Cut(parts[2], "=")
		if !assigned {
			return match
		}
		return parts[1] + shellQuoting.Replace(name) + "=xxx"
	})
}
