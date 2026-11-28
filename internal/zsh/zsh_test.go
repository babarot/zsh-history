package zsh

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// zshPath is zsh, or skips the test where it is missing, unless
// ZHIST_TEST_ZSH is set, as CI does.
func zshPath(t *testing.T) string {
	t.Helper()
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		if os.Getenv("ZHIST_TEST_ZSH") != "" {
			t.Fatal("ZHIST_TEST_ZSH is set but zsh is not found")
		}
		t.Skip("zsh is not found")
	}
	return zsh
}

// run runs script in zsh after the init code, and returns what it printed.
func run(t *testing.T, script string, args ...string) string {
	t.Helper()
	cmd := exec.Command(zshPath(t), append([]string{"-f", "-c", Init(Options{}) + "\n" + script, "zsh"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("zsh: %v: %s", err, out)
	}
	return string(out)
}

func TestNormalizeURL(t *testing.T) {
	for url, want := range map[string]string{
		"git@github.com:babarot/zsh-history.git":       "github.com/babarot/zsh-history",
		"git@github.com:babarot/zsh-history":           "github.com/babarot/zsh-history",
		"github.com:babarot/zsh-history.git":           "github.com/babarot/zsh-history",
		"https://github.com/babarot/zsh-history":       "github.com/babarot/zsh-history",
		"https://github.com/babarot/zsh-history.git":   "github.com/babarot/zsh-history",
		"https://github.com/babarot/zsh-history/":      "github.com/babarot/zsh-history",
		"https://user:token@GitHub.com/babarot/x.git":  "github.com/babarot/x",
		"ssh://git@github.com/babarot/zsh-history.git": "github.com/babarot/zsh-history",
		"ssh://git@github.com:22/babarot/x.git":        "github.com/babarot/x",
		"git://example.com/group/sub/project.git":      "example.com/group/sub/project",
		"/srv/git/project.git":                         "path:/srv/git/project.git",
		"../project":                                   "path:../project",
		"file:///srv/git/project.git":                  "path:file:///srv/git/project.git",
	} {
		got := run(t, `_zhist_normalize_url $1; print -r -- $REPLY`, url)
		if got != want+"\n" {
			t.Errorf("%s: got %q, want %q", url, strings.TrimSpace(got), want)
		}
	}
}

func TestConfigValue(t *testing.T) {
	for in, want := range map[string]string{
		` https://github.com/a/b.git`:             "https://github.com/a/b.git",
		` https://github.com/a/b.git # fetch URL`: "https://github.com/a/b.git",
		` https://github.com/a/b.git ; fetch URL`: "https://github.com/a/b.git",
		`https://github.com/a/b.git#x`:            "https://github.com/a/b.git",
		` "https://github.com/a/b.git" # quoted`:  "https://github.com/a/b.git",
		` "/path/with #hash and ;semi"`:           "/path/with #hash and ;semi",
		` /path/with\ space\\ and\"quote\" `:      `/path/with space\ and"quote"`,
		` "  spaced  "  `:                         "  spaced  ",
		` git@github.com:a/b.git	`:                "git@github.com:a/b.git",
		` a" b "c`:                                "a b c",
		``:                                        "",
	} {
		if got := run(t, `_zhist_config_value $1; print -r -- "[$REPLY]"`, in); got != "["+want+"]\n" {
			t.Errorf("%q: got %q, want %q", in, strings.TrimSpace(got), "["+want+"]")
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRepo(t *testing.T) {
	// A repository without origin is named by its physical path, as git
	// gives its toplevel
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// A clone, with origin among other sections
	write(t, filepath.Join(root, "clone/.git/config"), `[core]
	bare = false
[remote "upstream"]
	url = git@github.com:other/x.git
[Remote "origin"]
	fetch = +refs/heads/*:refs/remotes/origin/*
	URL = "https://github.com/babarot/x.git"
	url = git@github.com:second/url.git
[branch "main"]
	remote = origin
`)
	write(t, filepath.Join(root, "clone/sub/dir/file"), "")
	// A worktree of it, with gitdir relative and absolute
	write(t, filepath.Join(root, "clone/.git/worktrees/wt/commondir"), "../..\n")
	write(t, filepath.Join(root, "wt/.git"), "gitdir: "+filepath.Join(root, "clone/.git/worktrees/wt")+"\n")
	write(t, filepath.Join(root, "clone/.git/worktrees/wt2/commondir"), "../..\n")
	write(t, filepath.Join(root, "clone/wt2/.git"), "gitdir: ../.git/worktrees/wt2\n")
	// A submodule, whose git directory is inside the parent's
	write(t, filepath.Join(root, "clone/.git/modules/mod/config"), "[remote \"origin\"]\n\turl = git@gitlab.com:g/mod.git\n")
	write(t, filepath.Join(root, "clone/mod/.git"), "gitdir: ../.git/modules/mod\n")
	// No origin, an empty config, and none at all
	write(t, filepath.Join(root, "noorigin/.git/config"), "[remote \"upstream\"]\n\turl = git@github.com:a/b.git\n")
	write(t, filepath.Join(root, "empty/.git/config"), "")
	if err := os.MkdirAll(filepath.Join(root, "noconfig/.git"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "broken/.git"), "not a gitdir line\n")
	if err := os.MkdirAll(filepath.Join(root, "outside"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A directory reached through a symlink into a repository is in it, as
	// for git; the symlink lives outside
	if err := os.Symlink(filepath.Join(root, "clone/sub"), filepath.Join(root, "outside/link")); err != nil {
		t.Fatal(err)
	}
	// Forms git reads that git itself does not write
	write(t, filepath.Join(root, "continued/.git/config"), "[remote \"origin\"]\n\turl = https://github.com/right/\\\nrepo.git\n")
	write(t, filepath.Join(root, "inline/.git/config"), "[remote \"origin\"] url = https://github.com/right/inline.git\n")
	write(t, filepath.Join(root, "othercase/.git/config"), "[remote \"Origin\"]\n\turl = git@github.com:wrong/x.git\n[REMOTE \"origin\"]\n\turl = git@github.com:right/x.git\n")
	write(t, filepath.Join(root, "evenbackslash/.git/config"), "[remote \"origin\"]\n\turl = /srv/a\\\\\n\tpushurl = x\n")
	write(t, filepath.Join(root, "commented/.git/config"), "[remote \"origin\"] # the fork\n\turl = git@github.com:a/c.git # push here\n")

	for _, tt := range []struct{ dir, want string }{
		{"clone", "github.com/babarot/x"},
		{"clone/sub/dir", "github.com/babarot/x"},
		{"wt", "github.com/babarot/x"},
		{"clone/wt2", "github.com/babarot/x"},
		{"clone/mod", "gitlab.com/g/mod"},
		{"noorigin", "path:" + filepath.Join(root, "noorigin")},
		{"empty", "path:" + filepath.Join(root, "empty")},
		{"noconfig", "path:" + filepath.Join(root, "noconfig")},
		{"broken", "path:" + filepath.Join(root, "broken")},
		{"outside", ""},
		{"outside/link", "github.com/babarot/x"},
		{"outside/link/dir", "github.com/babarot/x"},
		{"commented", "github.com/a/c"},
		{"continued", "github.com/right/repo"},
		{"inline", "github.com/right/inline"},
		{"othercase", "github.com/right/x"},
		{"evenbackslash", `path:/srv/a\`},
	} {
		t.Run(tt.dir, func(t *testing.T) {
			// cd runs the chpwd hook, as in a shell
			got := run(t, `cd -- $1 && print -r -- "[$_zhist_repo]"`, filepath.Join(root, tt.dir))
			if got != "["+tt.want+"]\n" {
				t.Errorf("got %q, want %q", strings.TrimSpace(got), "["+tt.want+"]")
			}
		})
	}
}

// TestRepoOfRealGit checks the layout real git makes, worktrees included.
func TestRepoOfRealGit(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not found")
	}
	root := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command(gitPath, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	repo := filepath.Join(root, "repo")
	git(root, "init", "-q", repo)
	git(repo, "remote", "add", "origin", "git@github.com:babarot/zsh-history.git")
	git(repo, "commit", "-q", "--allow-empty", "-m", "x")
	git(repo, "worktree", "add", "-q", filepath.Join(root, "linked"))
	for _, dir := range []string{repo, filepath.Join(root, "linked")} {
		if got := run(t, `cd -- $1 && print -r -- $_zhist_repo`, dir); got != "github.com/babarot/zsh-history\n" {
			t.Errorf("%s: got %q", dir, got)
		}
	}
}

func TestRepoUpdates(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a/.git/config"), "[remote \"origin\"]\n\turl = git@github.com:x/a.git\n")
	write(t, filepath.Join(root, "b/.git/config"), "[remote \"origin\"]\n\turl = git@github.com:x/b.git\n")
	// Moving between repositories updates it, and a changed origin is seen
	// on the next cd
	got := run(t, `cd -- $1/a; print -r -- $_zhist_repo
cd -- $1/b; print -r -- $_zhist_repo
print -r -- "[remote \"origin\"]
	url = git@github.com:x/changed.git" > $1/a/.git/config
cd -- $1/a; print -r -- $_zhist_repo
cd -- $1; print -r -- "[$_zhist_repo]"`, root)
	want := "github.com/x/a\ngithub.com/x/b\ngithub.com/x/changed\n[]\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestFunction checks that the shell function passes $HISTFILE and the
// repository to the zhist on PATH.
func TestFunction(t *testing.T) {
	bin := t.TempDir()
	write(t, filepath.Join(bin, "zhist"), "#!/bin/sh\nprintf '%s|%s|%s|%s|%s|%s\\n' \"$ZHIST_HISTFILE\" \"$ZHIST_REPO\" \"$ZHIST_SETOPTS\" \"$ZHIST_HOOKS\" \"$ZHIST_SAVEHIST\" \"$*\"\n")
	if err := os.Chmod(filepath.Join(bin, "zhist"), 0o755); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write(t, filepath.Join(root, "r/.git/config"), "[remote \"origin\"]\n\turl = git@github.com:x/r.git\n")
	got := run(t, `path=($1 $path)
HISTFILE=/tmp/h
setopt share_history no_hist_save_by_copy
SAVEHIST=500
cd -- $2/r && zhist list --scope 'repo x'
zhist doctor
print -r -- "[${ZHIST_HISTFILE-unset}]"`, bin, root)
	// What doctor checks goes only to doctor. The init code of these tests
	// has the record hook and binds ^R
	want := "/tmp/h|github.com/x/r|||500|list --scope repo x\n/tmp/h|github.com/x/r|share_history|record search|500|doctor\n[unset]\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAlias checks that an alias named zhist does not stop the code loading.
func TestAlias(t *testing.T) {
	script := "alias zhist='echo alias'\n" + Init(Options{}) + "\nwhence -w zhist"
	out, err := exec.Command(zshPath(t), "-f", "-c", script).CombinedOutput()
	if err != nil || string(out) != "zhist: alias\n" {
		t.Errorf("%v: %q", err, out)
	}
	script = "alias zhist='echo alias'\n" + Init(Options{}) + "\nunalias zhist; whence -w zhist"
	out, err = exec.Command(zshPath(t), "-f", "-c", script).CombinedOutput()
	if err != nil || string(out) != "zhist: function\n" {
		t.Errorf("%v: %q", err, out)
	}
}

// TestUserOptions runs the code under options a user may have set, which
// must not change what it finds.
func TestUserOptions(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "r/.git/config"), "[remote \"origin\"]\n\turl = git@github.com:x/r.git\n")
	for _, opts := range []string{"ksh_arrays", "no_glob", "sh_word_split", "no_unset", "err_exit", "extended_glob", "no_short_loops", "posix_builtins", "sh_glob", "ignore_braces", "warn_create_global", "glob_subst", "rc_expand_param"} {
		// Set before the init code, as in a .zshrc, and the shell starts in
		// the repository
		script := "setopt " + opts + "\ncd -- $1/r\n" + Init(Options{}) + "\nprint -r -- $_zhist_repo\ncd /; cd -- $1/r; print -r -- $_zhist_repo"
		out, err := exec.Command(zshPath(t), "-f", "-c", script, "zsh", root).CombinedOutput()
		if err != nil || string(out) != "github.com/x/r\ngithub.com/x/r\n" {
			t.Errorf("%s: %v: %q", opts, err, out)
		}
	}
}
