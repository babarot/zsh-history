package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/babarot/zsh-history/internal/hash"

	"github.com/babarot/zsh-history/internal/config"
)

// setup writes a HISTFILE and records, and points zhist at them.
func setup(t *testing.T, histfile, recs string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "zsh_history")
	if err := os.WriteFile(path, []byte(histfile), 0o600); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(dir, "data")
	if err := os.MkdirAll(filepath.Join(data, "zhist"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "zhist", "records.tsv"), []byte(recs), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvHistfile, path)
	// Never the config of the one running the tests
	t.Setenv(config.EnvConfig, filepath.Join(dir, "config.yaml"))
	t.Setenv(EnvRepo, "")
	t.Setenv("XDG_DATA_HOME", data)
}

func c(t int, text, dir, repo string) string {
	return strings.Join([]string{"c", strconv.Itoa(t), hash.Sum(text), dir, repo}, "\t") + "\n"
}

const testHistfile = ": 1:0;git status\n: 2:0;ls\n: 3:0;make\\\n  test\n: 4:0;go test ./...\n"

func recs() string {
	return "v\t1\n" +
		c(1, "git status", "/src/a", "github.com/x/a") +
		c(4, "go test ./...", "/src/b", "github.com/x/a") +
		c(3, "make\n  test", "/elsewhere", "")
}

func TestList(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		repo string
		want string
	}{
		{"global", nil, "", "go test ./...\nmake\\n  test\nls\ngit status\n"},
		{"dir", []string{"--scope", "dir", "--dir", "/src/a"}, "", "git status\nls\n"},
		{"repo from the shell", []string{"--scope", "repo"}, "github.com/x/a", "go test ./...\ngit status\nls\n"},
		{"repo given", []string{"--scope", "repo", "--repo", "github.com/x/a"}, "github.com/y/other", "go test ./...\ngit status\nls\n"},
		{"repo outside one", []string{"--scope", "repo"}, "", "ls\n"},
		{"dir, unrecorded hidden", []string{"--scope", "dir", "--dir", "/src/a", "--unrecorded", "hide"}, "", "git status\n"},
		{"repo, unrecorded hidden", []string{"--scope", "repo", "--unrecorded", "hide"}, "github.com/x/a", "go test ./...\ngit status\n"},
		{"unrecorded hidden, none run here", []string{"--scope", "repo", "--unrecorded", "hide"}, "", "ls\n"},
		{"unrecorded hidden, only they match", []string{"--scope", "dir", "--dir", "/src/a", "--unrecorded", "hide", "--query", "ls"}, "", "ls\n"},
		{"global, unrecorded hidden", []string{"--unrecorded", "hide"}, "", "go test ./...\nmake\\n  test\nls\ngit status\n"},
		{"query", []string{"--query", "GO"}, "", ""},
		{"query folds", []string{"--query", "t s"}, "", "go test ./...\nmake\\n  test\ngit status\n"},
		{"tsv", []string{"--scope", "dir", "--dir", "/src/a", "--format", "tsv"}, "", "1\t1\t" + hash.Sum("git status") + "\tgit status\n0\t0\t" + hash.Sum("ls") + "\tls\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setup(t, testHistfile, recs())
			t.Setenv(EnvRepo, tt.repo)
			stdout, stderr, code := zhist(t, append([]string{"list"}, tt.args...)...)
			if code != 0 || stderr != "" {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			if stdout != tt.want {
				t.Errorf("got\n%s\nwant\n%s", stdout, tt.want)
			}
		})
	}
}

func TestListDirDefaultsToHere(t *testing.T) {
	here := t.TempDir()
	// The records hold the path zsh's $PWD gives, which on macOS for a
	// temporary directory is not the one with symlinks resolved
	setup(t, "pwd\nls\n", c(1, "pwd", here, ""))
	t.Chdir(here)
	t.Setenv("PWD", here)
	stdout, _, code := zhist(t, "list", "--scope", "dir")
	if code != 0 || stdout != "pwd\nls\n" {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
}

func TestListFails(t *testing.T) {
	t.Run("no HISTFILE", func(t *testing.T) {
		setup(t, "", "")
		t.Setenv(EnvHistfile, "")
		_, stderr, code := zhist(t, "list")
		if code != 1 || !strings.Contains(stderr, EnvHistfile+" is not set") {
			t.Errorf("exit %d, stderr %q", code, stderr)
		}
	})
	t.Run("HISTFILE missing", func(t *testing.T) {
		setup(t, "", "")
		t.Setenv(EnvHistfile, filepath.Join(t.TempDir(), "nope"))
		if _, _, code := zhist(t, "list"); code != 1 {
			t.Errorf("exit %d", code)
		}
	})
	t.Run("records newer", func(t *testing.T) {
		setup(t, "ls\n", "v\t2\n")
		_, stderr, code := zhist(t, "list")
		if code != 1 || !strings.Contains(stderr, "does not read") {
			t.Errorf("exit %d, stderr %q", code, stderr)
		}
	})
	for _, args := range [][]string{{"list", "--scope", "all"}, {"list", "--format", "json"}, {"list", "--unrecorded", "show"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			setup(t, "ls\n", "")
			if _, _, code := zhist(t, args...); code != 2 {
				t.Errorf("exit %d, want 2", code)
			}
		})
	}
}
