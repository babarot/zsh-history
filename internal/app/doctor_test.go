package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/zsh-history/internal/history"
	"github.com/babarot/zsh-history/internal/search"
)

func doctorEnv(t *testing.T, setopts, hooks, colorterm string) {
	t.Helper()
	setup(t, "ls\n", "v\t1\n")
	t.Setenv(EnvSetopts, setopts)
	t.Setenv(EnvHooks, hooks)
	t.Setenv(EnvSavehist, "1000")
	t.Setenv("COLORTERM", colorterm)
}

func TestDoctor(t *testing.T) {
	t.Run("all well", func(t *testing.T) {
		doctorEnv(t, "share_history extended_history hist_save_by_copy", "record search", "truecolor")
		stdout, _, code := zhist(t, "doctor")
		if code != 0 || strings.Contains("\n"+stdout, "\nfail") || strings.Contains("\n"+stdout, "\nwarn") {
			t.Errorf("exit %d:\n%s", code, stdout)
		}
	})
	t.Run("warnings only", func(t *testing.T) {
		doctorEnv(t, "inc_append_history", "record", "")
		stdout, _, code := zhist(t, "doctor")
		if code != 0 || strings.Count("\n"+stdout, "\nwarn") != 4 || !strings.Contains(stdout, "setopt extended_history") || strings.Contains("\n"+stdout, "\nfail") {
			t.Errorf("exit %d:\n%s", code, stdout)
		}
	})
	for _, tt := range []struct {
		name, setopts, hooks, want string
		before                     func(t *testing.T)
	}{
		{"not saved as run", "hist_save_by_copy", "record search", "setopt share_history", nil},
		{"no record hook", "share_history hist_save_by_copy", "search", "--no-record", nil},
		{"records readable by others", "share_history hist_save_by_copy", "record search", "chmod 600", func(t *testing.T) {
			path := filepath.Join(os.Getenv("XDG_DATA_HOME"), "zhist", "records.tsv")
			if err := os.Chmod(path, 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"SAVEHIST 0", "share_history hist_save_by_copy", "record search", "SAVEHIST=", func(t *testing.T) {
			t.Setenv(EnvSavehist, "0")
		}},
		{"records not readable", "share_history hist_save_by_copy", "record search", "chmod 600", func(t *testing.T) {
			path := filepath.Join(os.Getenv("XDG_DATA_HOME"), "zhist", "records.tsv")
			if err := os.Chmod(path, 0o200); err != nil {
				t.Fatal(err)
			}
		}},
		{"lock file not writable", "share_history hist_save_by_copy", "record search", "records.lock", func(t *testing.T) {
			lock := filepath.Join(os.Getenv("XDG_DATA_HOME"), "zhist", "records.lock")
			if err := os.WriteFile(lock, nil, 0o400); err != nil {
				t.Fatal(err)
			}
		}},
		{"lock file cannot be made", "share_history hist_save_by_copy", "record search", "lock file cannot be made", func(t *testing.T) {
			dir := filepath.Join(os.Getenv("XDG_DATA_HOME"), "zhist")
			if err := os.Chmod(dir, 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		}},
		{"HISTFILE unreadable", "share_history hist_save_by_copy", "record search", "no such file", func(t *testing.T) {
			t.Setenv(EnvHistfile, filepath.Join(t.TempDir(), "nope"))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doctorEnv(t, tt.setopts, tt.hooks, "truecolor")
			if tt.before != nil {
				tt.before(t)
			}
			stdout, stderr, code := zhist(t, "doctor")
			if code != 1 || stderr != "" || !strings.Contains("\n"+stdout, "\nfail") || !strings.Contains(stdout, tt.want) {
				t.Errorf("exit %d, stderr %q:\n%s", code, stderr, stdout)
			}
		})
	}
	t.Run("not through the shell function", func(t *testing.T) {
		doctorEnv(t, "", "", "")
		os.Unsetenv(EnvHistfile)
		stdout, _, code := zhist(t, "doctor")
		if code != 1 || !strings.Contains(stdout, "eval \"$(zhist init zsh)\"") || strings.Count(stdout, "\n") > 2 {
			t.Errorf("exit %d:\n%s", code, stdout)
		}
	})
	t.Run("no records yet", func(t *testing.T) {
		doctorEnv(t, "share_history hist_save_by_copy", "record search", "truecolor")
		data := filepath.Join(t.TempDir(), "fresh")
		t.Setenv("XDG_DATA_HOME", data)
		stdout, _, code := zhist(t, "doctor")
		if code != 0 || !strings.Contains(stdout, "can be made (none yet)") {
			t.Errorf("exit %d:\n%s", code, stdout)
		}
	})
}

func TestDoctorConfig(t *testing.T) {
	for _, tt := range []struct {
		name, config string
		code         int
		want         string
	}{
		{"none", "", 0, "no config file at"},
		{"valid", "ui:\n  theme: nord\n", 0, "is valid"},
		{"unknown key", "ui:\n  tint: red\n", 1, "tint"},
		{"unknown value", "ui:\n  theme: solarized\n", 1, `ui.theme: unknown value "solarized"`},
		{"unknown vim start", "controls:\n  vim:\n    start: visual\n", 1, `controls.vim.start: unknown value "visual"`},
		{"keys under ui", "ui:\n  keys:\n    hide: [ctrl+x]\n", 1, "keys"},
		{"vim as a bool", "controls:\n  vim: true\n", 1, "[2:"},
		{"unknown key action", "controls:\n  keys:\n    hid: [ctrl+x]\n", 1, `controls.keys: unknown action "hid"`},
		{"flow control key", "controls:\n  keys:\n    hide: [ctrl+s]\n", 0, "flow control"},
		{"flow control key in vim", "controls:\n  vim:\n    keys:\n      to_normal: [ctrl+q]\n", 0, "controls.vim.keys.to_normal: ctrl+q"},
		{"vim keys of v0.2.0", "controls:\n  vim:\n    keys:\n      normal: [ctrl+o]\n", 1, "are now controls.vim.keys.to_normal"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doctorEnv(t, "share_history extended_history hist_save_by_copy", "record search", "truecolor")
			if tt.config != "" {
				if err := os.WriteFile(os.Getenv("ZHIST_CONFIG"), []byte(tt.config), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			stdout, _, code := zhist(t, "doctor")
			if code != tt.code || !strings.Contains(stdout, tt.want) {
				t.Errorf("exit %d:\n%s", code, stdout)
			}
		})
	}
}

func TestShortConfigError(t *testing.T) {
	t.Setenv("ZHIST_CONFIG", "/a/b/config.yaml")
	if got := shortConfigError(errors.New("/a/b/config.yaml: ui.match: unknown")); got != "config.yaml: ui.match: unknown" {
		t.Errorf("%q", got)
	}
	if got := shortConfigError(errors.New("other")); got != "config: other" {
		t.Errorf("%q", got)
	}
}

func TestBrokenConfigUnbindsHide(t *testing.T) {
	doctorEnv(t, "share_history", "record search", "truecolor")
	if err := os.WriteFile(os.Getenv("ZHIST_CONFIG"), []byte("controls:\n  keys: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	u, err := loadUI()
	if err == nil {
		t.Fatal("no error")
	}
	m := search.New(search.Of([]history.Command{{Text: "ls"}}), history.Global, "", 80, 30)
	hidden := 0
	m.OnHide(func(history.Command) error { hidden++; return nil }, 0)
	m.SetKeys(u.keys)
	m.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	if hidden != 0 {
		t.Errorf("ctrl+x hid with a broken config")
	}
}

func TestVimKeysOfOldConfigKeepVim(t *testing.T) {
	// The keys of v0.2.0 are an error of the keys: vim mode and the look
	// still hold
	doctorEnv(t, "share_history", "record search", "truecolor")
	if err := os.WriteFile(os.Getenv("ZHIST_CONFIG"), []byte("ui:\n  theme: nord\ncontrols:\n  vim:\n    enabled: true\n    keys:\n      down: [ctrl+j]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	u, err := loadUI()
	if err == nil || !strings.Contains(err.Error(), "controls.vim.keys.down: the actions of normal and visual are now under controls.vim.keys.normal") {
		t.Fatalf("error %v", err)
	}
	if !u.vim || u.look.Theme != "nord" {
		t.Errorf("vim %v, look %+v", u.vim, u.look)
	}
}

func TestStartScope(t *testing.T) {
	for _, tt := range []struct {
		yaml string
		repo string
		want history.Scope
	}{
		{"", "github.com/x/a", history.Global},
		{"controls:\n  start_scope: repo\n", "github.com/x/a", history.Repo},
		{"controls:\n  start_scope: repo\n", "path:/src/a", history.Repo},
		{"controls:\n  start_scope: repo\n", "", history.Global},
		{"controls:\n  start_scope: dir\n", "", history.Dir},
	} {
		doctorEnv(t, "share_history", "record search", "truecolor")
		if err := os.WriteFile(os.Getenv("ZHIST_CONFIG"), []byte(tt.yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		u, err := loadUI()
		if err != nil {
			t.Fatalf("%q: %v", tt.yaml, err)
		}
		if got := startScope(u.start, history.Where{Dir: "/src/a", Repo: tt.repo}); got != tt.want {
			t.Errorf("%q in %q: %v, want %v", tt.yaml, tt.repo, got, tt.want)
		}
	}
	// A value it does not know is an error, and global
	doctorEnv(t, "share_history", "record search", "truecolor")
	if err := os.WriteFile(os.Getenv("ZHIST_CONFIG"), []byte("controls:\n  start_scope: here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	u, err := loadUI()
	if err == nil || !strings.Contains(err.Error(), `controls.start_scope: unknown value "here" (global, dir, repo)`) || u.start != history.Global {
		t.Errorf("start %v, error %v", u.start, err)
	}
}
