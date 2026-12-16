package actions

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/TimothyYe/skm/completions"
	"github.com/TimothyYe/skm/internal/models"
	"github.com/TimothyYe/skm/internal/utils"
	"github.com/fatih/color"
	"gopkg.in/urfave/cli.v1"
)

// CompleteCommand is the hidden command the completion scripts call to get
// candidates.
const CompleteCommand = "__complete"

// fileNames tells the completion scripts to offer file names.
const fileNames = ":files"

// Completion prints the completion script for a shell.
func Completion(c *cli.Context) error {
	var script string
	switch c.Args().First() {
	case "bash":
		script = completions.Bash
	case "zsh":
		script = completions.Zsh
	case "fish":
		script = completions.Fish
	default:
		// Exit through stderr: the shell evaluates whatever is on stdout.
		return cli.NewExitError("usage: skm completion bash|zsh|fish", 1)
	}
	fmt.Fprint(c.App.Writer, script)
	return nil
}

// Complete prints the candidates for the last of its arguments, which are the
// words typed after "skm" up to the cursor. Each line is a value, optionally
// followed by a tab and a description. Matching against the typed text is left
// to the shell.
func Complete(c *cli.Context) error {
	// Loading keys reports problems on stdout, where the shell would take them
	// for candidates.
	defer func(w io.Writer) { color.Output = w }(color.Output)
	color.Output = io.Discard

	env := &models.Environment{
		StorePath: c.GlobalString("store-path"),
		SSHPath:   c.GlobalString("ssh-path"),
	}
	for _, candidate := range complete(c.App, env, c.Args()) {
		fmt.Fprintln(c.App.Writer, candidate)
	}
	return nil
}

type candidateFunc func(app *cli.App, env *models.Environment) []string

// argCandidates maps a command to the candidates for its positional argument,
// and "command --flag" to the candidates for that flag's value. Flags go by the
// first name they are declared with. Anything not listed offers nothing.
var argCandidates = map[string]candidateFunc{
	"use":           keyAliases,
	"delete":        keyAliases,
	"rename":        keyAliases,
	"display":       keyAliases,
	"export":        keyAliases,
	"fingerprint":   keyAliases,
	"info":          keyAliases,
	"passphrase":    keyAliases,
	"publish":       keyAliases,
	"cache":         keyAliases,
	"hook ls":       keyAliases,
	"trash restore": trashedKeys,
	"import":        files,
	"restore":       files,
	"completion":    shells,
	"help":          commandNames,

	"--store-path":            files,
	"--ssh-path":              files,
	"--restic-path":           files,
	"create --t":              keyTypes,
	"ls --type":               keyTypes,
	"copy --key":              keyAliases,
	"backup --password-file":  files,
	"restore --password-file": files,
	"export --output":         files,
}

func complete(app *cli.App, env *models.Environment, words []string) []string {
	if len(words) == 0 {
		words = []string{""}
	}
	typed, current := words[:len(words)-1], words[len(words)-1]

	var (
		path     string   // command named so far, e.g. "trash restore"
		args     []string // positional arguments given to it
		pending  string   // flag still waiting for its value
		onlyArgs bool     // "--" was given
	)
	commands, flags := app.Commands, app.Flags

	setFlag := func(name, value string) {
		if path == "" && name == "store-path" {
			env.StorePath = expandHome(value)
		}
	}

	for _, word := range typed {
		switch {
		case pending != "":
			setFlag(pending, word)
			pending = ""
		case word == "--" && !onlyArgs:
			onlyArgs = true
		case isFlag(word) && !onlyArgs:
			name, value, hasValue := strings.Cut(word, "=")
			name = valueFlagName(flags, name)
			if hasValue {
				setFlag(name, value)
			} else {
				pending = name
			}
		case len(commands) > 0:
			i := slices.IndexFunc(commands, func(c cli.Command) bool { return c.HasName(word) })
			if i < 0 {
				return nil
			}
			path = strings.TrimSpace(path + " " + commands[i].Name)
			flags = append(slices.Clone(commands[i].Flags), cli.HelpFlag)
			commands = commands[i].Subcommands
		default:
			args = append(args, word)
		}
	}

	lookup := func(key string) []string {
		if f, ok := argCandidates[strings.TrimSpace(key)]; ok {
			return f(app, env)
		}
		return nil
	}

	switch {
	case pending != "":
		return lookup(path + " --" + pending)
	case isFlag(current) && !onlyArgs:
		name, _, hasValue := strings.Cut(current, "=")
		if !hasValue {
			return flagNames(flags)
		}
		values := lookup(path + " --" + valueFlagName(flags, name))
		if len(values) == 1 && values[0] == fileNames {
			return values
		}
		for i := range values {
			values[i] = name + "=" + values[i]
		}
		return values
	case len(commands) > 0:
		return describeCommands(commands)
	case len(args) > 0 && path != "delete":
		// Only delete takes more than one key.
		return nil
	}
	return slices.DeleteFunc(lookup(path), func(candidate string) bool {
		value, _, _ := strings.Cut(candidate, "\t")
		return slices.Contains(args, value)
	})
}

func isFlag(word string) bool {
	return strings.HasPrefix(word, "-")
}

// valueFlagName returns the first declared name of the flag typed as word
// ("-k", "--key"), or "" if it is unknown or takes no value.
func valueFlagName(flags []cli.Flag, word string) string {
	word = strings.TrimLeft(word, "-")
	for _, f := range flags {
		names := splitFlagNames(f)
		if !slices.Contains(names, word) {
			continue
		}
		if _, isBool := f.(cli.BoolFlag); isBool {
			return ""
		}
		return names[0]
	}
	return ""
}

func splitFlagNames(f cli.Flag) []string {
	names := strings.Split(f.GetName(), ",")
	for i := range names {
		names[i] = strings.TrimSpace(names[i])
	}
	return names
}

func flagNames(flags []cli.Flag) []string {
	out := make([]string, 0, len(flags))
	for _, f := range flags {
		name := splitFlagNames(f)[0]
		if len(name) == 1 {
			name = "-" + name
		} else {
			name = "--" + name
		}
		var usage string
		switch f := f.(type) {
		case cli.BoolFlag:
			usage = f.Usage
		case cli.StringFlag:
			usage = f.Usage
		case cli.IntFlag:
			usage = f.Usage
		}
		out = append(out, describe(name, usage))
	}
	return out
}

func describeCommands(commands []cli.Command) []string {
	var out []string
	for _, c := range commands {
		if !c.Hidden {
			out = append(out, describe(c.Name, c.Usage))
		}
	}
	return out
}

func describe(value, description string) string {
	if description == "" {
		return value
	}
	return value + "\t" + description
}

func expandHome(path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return path
}

func commandNames(app *cli.App, _ *models.Environment) []string {
	return describeCommands(app.Commands)
}

func keyAliases(_ *cli.App, env *models.Environment) []string {
	var out []string
	for alias, key := range utils.LoadSSHKeys(env) {
		row := buildRowLite(alias, key)
		out = append(out, describe(alias, strings.TrimSpace(row.Type+" "+row.Comment)))
	}
	sort.Strings(out)
	return out
}

func trashedKeys(_ *cli.App, env *models.Environment) []string {
	entries, _ := utils.ListTrash(env)
	var out []string
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

func keyTypes(*cli.App, *models.Environment) []string {
	var out []string
	for _, kt := range models.SupportedKeyTypes {
		out = append(out, kt.Name)
	}
	sort.Strings(out)
	return out
}

func shells(*cli.App, *models.Environment) []string {
	return []string{"bash", "zsh", "fish"}
}

func files(*cli.App, *models.Environment) []string {
	return []string{fileNames}
}
