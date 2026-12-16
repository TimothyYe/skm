package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/TimothyYe/skm/completions"
	"github.com/TimothyYe/skm/internal/actions"
)

// seedStore creates a store with the keys "personal" and "work", one trashed
// key, and a global hooks folder, which must never be offered as a key.
func seedStore(t *testing.T) string {
	t.Helper()
	store := t.TempDir()
	for _, dir := range []string{"work", "personal", ".trash/old-20260521150412"} {
		writeStoreFile(t, filepath.Join(store, dir, "id_ed25519"), "private")
		writeStoreFile(t, filepath.Join(store, dir, "id_ed25519.pub"), "ssh-ed25519 AAAA me@host")
	}
	writeStoreFile(t, filepath.Join(store, "hooks", "post-use"), "#!/bin/sh")
	return store
}

func writeStoreFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

// completeWords returns the raw candidate lines for the given words.
func completeWords(t *testing.T, store string, words ...string) []string {
	t.Helper()
	var out bytes.Buffer
	app := newApp()
	app.Writer = &out
	args := []string{"skm", "--store-path", store, "--ssh-path", t.TempDir(), actions.CompleteCommand}
	if err := app.Run(append(args, words...)); err != nil {
		t.Fatalf("complete %q: %v", words, err)
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
}

func values(lines []string) string {
	var out []string
	for _, line := range lines {
		value, _, _ := strings.Cut(line, "\t")
		out = append(out, value)
	}
	return strings.Join(out, " ")
}

func TestComplete(t *testing.T) {
	store := seedStore(t)
	const keys = "personal work"
	const keyTypes = "ecdsa-sk ed25519 ed25519-sk rsa"

	tests := []struct {
		words string // separated by spaces; a trailing space means an empty last word
		want  string
	}{
		{"use ", keys},
		{"u ", keys},
		{"use w", keys}, // matching is up to the shell
		{"use work ", ""},
		{"delete ", keys},
		{"delete work ", "personal"},
		{"delete -y work ", "personal"},
		{"rename ", keys},
		{"rename work ", ""},
		{"display ", keys},
		{"export ", keys},
		{"fingerprint ", keys},
		{"info ", keys},
		{"passphrase ", keys},
		{"publish ", keys},
		{"publish --github ", keys},
		{"publish --title x ", keys},
		{"publish --title=x ", keys},
		{"publish --token ", ""},
		{"cache --add ", keys},
		{"create ", ""},

		{"trash ", "ls restore empty"},
		{"trash restore ", "old-20260521150412"},
		{"hook ", "ls"},
		{"hook ls ", keys},
		{"hook list ", keys},
		{"completion ", "bash zsh fish"},
		{"nosuch ", ""},

		{"copy --key ", keys},
		{"copy -k ", keys},
		{"copy --key=w", "--key=personal --key=work"},
		{"copy --key work ", ""},
		{"create -t ", keyTypes},
		{"ls --type ", keyTypes},
		{"ls -t ", keyTypes},
		{"ls -", "--long --quiet --json --type --help"},
		{"copy -", "-p --key --pick --dry-run --help"},
		{"use -- ", keys},

		{"import ", ":files"},
		{"restore ", ":files"},
		{"backup --password-file ", ":files"},
		{"restore --password-file ", ":files"},
		{"export --output ", ":files"},
		{"export --output=x", ":files"},
		{"--store-path ", ":files"},
		{"--ssh-path ", ":files"},
		{"--restic-path ", ":files"},
		{"-", "--store-path --ssh-path --restic-path --help --version"},
	}
	for _, tt := range tests {
		t.Run(tt.words, func(t *testing.T) {
			if got := values(completeWords(t, store, strings.Split(tt.words, " ")...)); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestComplete_CommandsMatchApp(t *testing.T) {
	var want []string
	for _, c := range initCommands() {
		if c.Name != actions.CompleteCommand {
			want = append(want, c.Name)
		}
	}
	want = append(want, "help")

	store := seedStore(t)
	for _, words := range [][]string{{""}, {}, {"help", ""}} {
		if got := values(completeWords(t, store, words...)); got != strings.Join(want, " ") {
			t.Errorf("complete %q = %q, want %q", words, got, want)
		}
	}
}

func TestComplete_Descriptions(t *testing.T) {
	store := seedStore(t)
	if got := completeWords(t, store, "use", ""); !slices.Contains(got, "work\ted25519 me@host") {
		t.Errorf("key description missing: %q", got)
	}
	if got := completeWords(t, store, "ls", "-"); !slices.Contains(got, "--json\tOutput as JSON for scripting") {
		t.Errorf("flag description missing: %q", got)
	}
}

func TestComplete_TypedStorePathWins(t *testing.T) {
	typed := seedStore(t)
	for _, words := range [][]string{
		{"--store-path", typed, "use", ""},
		{"--store-path=" + typed, "use", ""},
	} {
		if got := values(completeWords(t, t.TempDir(), words...)); got != "personal work" {
			t.Errorf("complete %q = %q", words, got)
		}
	}
}

func TestComplete_MissingStoreIsSilent(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if got := values(completeWords(t, missing, "use", "")); got != "" {
		t.Errorf("got %q, want no candidates", got)
	}
}

func TestCompletionScripts(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			var out bytes.Buffer
			app := newApp()
			app.Writer = &out
			if err := app.Run([]string{"skm", "completion", shell}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "skm "+actions.CompleteCommand) {
				t.Fatalf("script does not call %s:\n%s", actions.CompleteCommand, out.String())
			}
			if _, err := exec.LookPath(shell); err != nil {
				t.Skipf("%s not installed", shell)
			}
			script := filepath.Join(t.TempDir(), "skm."+shell)
			writeStoreFile(t, script, out.String())
			if msg, err := exec.Command(shell, "-n", script).CombinedOutput(); err != nil {
				t.Errorf("syntax check: %v\n%s", err, msg)
			}
		})
	}
}

// TestBashCompletionFunction runs the bash function against a stub skm. It
// covers what each bash version does with the typed line; only a real terminal
// shows what readline then inserts.
func TestBashCompletionFunction(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("needs bash")
	}
	bin := t.TempDir()
	stub := "#!/bin/sh\nprintf 'work\\ted25519\\nme@corp\\n--key=work\\n$(id)\\n'\n"
	if err := os.WriteFile(filepath.Join(bin, "skm"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}

	tests := []struct{ line, want string }{
		{"skm use w", "work"},
		{"skm use me@c", "@corp"},
		{"skm copy --key=w", "work"},
		{"skm use $", `\$\(id\)`}, // quoted, never evaluated
		{"skm use zzz", ""},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			cmd := exec.Command(bash, "-c", completions.Bash+`
COMP_WORDBREAKS=$' \t\n"\'@><=;|&(:'
COMP_LINE="$1" COMP_POINT=${#1}
_skm_complete
printf '%s' "${COMPREPLY[*]}"`, "bash", tt.line)
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if string(out) != tt.want {
				t.Errorf("got %q, want %q", out, tt.want)
			}
		})
	}
}
