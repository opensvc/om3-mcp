package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// envFlag is an --env flag of a command line and its value, one word as
// go-shellquote, which om3 logs its commands with, quotes it. A quote left
// open, by a line cut, runs to the end of the text.
var envFlag = regexp.MustCompile(`(?s)((?:^|\s)--env(?:=|\s+))((?:'[^']*(?:'|$)|"(?:\\.|[^"\\])*(?:"|\\?$)|\\(?:.|$)|[^ \t\n'"\\])+)`)

// engineEnvFlag is an -e flag of the command line of a container engine,
// which om3 logs with no quoting: its value runs to the next word starting
// with a dash.
var engineEnvFlag = regexp.MustCompile(`( -e [^ =]+=)(?:[^ ]| +[^ -])*`)

// maskedEnv is a NAME=value om masked itself, with what the text puts after
// it, as the quote or the bracket closing the command line.
var maskedEnv = regexp.MustCompile(`^[^'"\\=]+=xxx(?:[\]:,;)]*$|')`)

var shellQuoting = strings.NewReplacer(`'`, "", `"`, "", `\`, "")

// maskEnvValues masks the values of the --env NAME=value flags of a text, as
// --env NAME=xxx, the way om masks them in its own logs. The daemon logs and
// keeps the command line of a task run asked through its API with the values
// in clear, and the run of a container task logs the one of its engine, the
// values in its -e flags. It takes the text as the daemon gives it, before it
// is cut or its spaces are changed.
func maskEnvValues(text string) string {
	return maskEngineEnv(maskEnvFlags(text))
}

// maskEngineEnv masks the -e flags om3 gives a container engine. They come
// before the labels of om3, which every run has: what follows is the
// run_args, the image and the command of the configuration, left as they are.
func maskEngineEnv(text string) string {
	_, run, found := strings.Cut(text, " container run ")
	if !found {
		return text
	}
	flags, rest := run, ""
	if labels := strings.Index(run, " --label com.opensvc."); labels >= 0 {
		flags, rest = run[:labels], run[labels:]
	}
	// The cut leaves out the space before the first flag.
	return text[:len(text)-len(run)-1] + engineEnvFlag.ReplaceAllString(" "+flags, "${1}xxx") + rest
}

// maskGivenEnv masks the NAME=value variables given to a run wherever the
// text holds them as they are: what a value holds, a space or a dash, does
// not matter, unlike in the flags of a command line read back. The longest
// first: a variable may end with another.
func maskGivenEnv(text string, env []string) string {
	env = slices.SortedFunc(slices.Values(env), func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	for _, variable := range env {
		if name, value, _ := strings.Cut(variable, "="); value != "" {
			text = strings.ReplaceAll(text, variable, name+"=xxx")
		}
	}
	return text
}

func maskEnvFlags(text string) string {
	if !strings.Contains(text, "--env") {
		return text
	}
	return envFlag.ReplaceAllStringFunc(text, func(match string) string {
		parts := envFlag.FindStringSubmatch(match)
		if end := maskedEnv.FindStringIndex(parts[2]); end != nil {
			return parts[1] + parts[2][:end[1]] + maskEnvFlags(parts[2][end[1]:])
		}
		name, _, assigned := strings.Cut(parts[2], "=")
		if !assigned {
			return match
		}
		return parts[1] + shellQuoting.Replace(name) + "=xxx"
	})
}
