package app

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/babarot/zsh-history/internal/config"
	"github.com/babarot/zsh-history/internal/histfile"
	"github.com/babarot/zsh-history/internal/records"
)

// The environment the shell function passes for doctor: the history options
// that are on, and which of zhist's hooks are in place.
const (
	EnvSetopts  = "ZHIST_SETOPTS"
	EnvHooks    = "ZHIST_HOOKS"
	EnvSavehist = "ZHIST_SAVEHIST"
)

// check is one thing doctor looks at: what it is, whether it holds, and
// what to do when it does not. A warning does not fail doctor.
type check struct {
	what, fix string
	ok, warn  bool
}

func newDoctorCommand(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "check that the shell is set up for zhist",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			checks := doctor()
			failed := 0
			for _, c := range checks {
				mark := "ok  "
				switch {
				case !c.ok && c.warn:
					mark = "warn"
				case !c.ok:
					mark = "fail"
					failed++
				}
				if _, err := fmt.Fprintf(stdout, "%s  %s\n", mark, c.what); err != nil {
					return err
				}
				if !c.ok && c.fix != "" {
					fmt.Fprintf(stdout, "      %s\n", c.fix)
				}
			}
			if failed > 0 {
				return exitWith(1)
			}
			return nil
		},
	}
}

func doctor() []check {
	var checks []check
	histPath, fromShell := os.LookupEnv(EnvHistfile)
	checks = append(checks, check{
		what: "run through the shell function from eval \"$(zhist init zsh)\"",
		ok:   fromShell,
		fix:  "add eval \"$(zhist init zsh)\" to .zshrc, open a new shell, and run zhist doctor there",
	})
	if !fromShell {
		return checks
	}
	setopts := strings.Fields(os.Getenv(EnvSetopts))
	hooks := strings.Fields(os.Getenv(EnvHooks))
	on := func(o string) bool { return slices.Contains(setopts, o) }

	commands, err := histfile.Read(histPath)
	c := check{what: "$HISTFILE is " + histPath + ", readable", ok: histPath != "" && err == nil}
	switch {
	case histPath == "":
		c.what, c.fix = "$HISTFILE is set", "set HISTFILE in .zshrc, for example HISTFILE=~/.zsh_history"
	case err != nil:
		c.fix = err.Error()
	case len(commands) == 0:
		c.ok, c.warn, c.what = false, true, "$HISTFILE "+histPath+" has commands"
		c.fix = "it is empty: zsh saves commands there as you run them, with SAVEHIST set"
	}
	checks = append(checks, c)

	savehist, _ := strconv.Atoi(os.Getenv(EnvSavehist))
	checks = append(checks, check{
		what: "zsh saves history to $HISTFILE (SAVEHIST is above 0)",
		ok:   savehist > 0,
		fix:  "set SAVEHIST in .zshrc, for example SAVEHIST=100000",
	})
	checks = append(checks, check{
		what: "commands are saved as they run (inc_append_history, inc_append_history_time or share_history)",
		ok:   on("inc_append_history") || on("inc_append_history_time") || on("share_history"),
		fix:  "setopt share_history, or inc_append_history: without, a command reaches $HISTFILE only when its shell exits",
	})
	checks = append(checks, check{
		what: "the hook that records where commands run is in place",
		ok:   slices.Contains(hooks, "record"),
		fix:  "it is left out with zhist init zsh --no-record, or another plugin reset precmd_functions after zhist",
	})
	checks = append(checks, check{
		what: "the search is bound to a key",
		ok:   slices.Contains(hooks, "search"),
		warn: true,
		fix:  "bind it with bindkey KEY zhist-search, or drop --no-bind",
	})
	if !on("extended_history") {
		checks = append(checks, check{
			what: "zsh saves when each command started (extended_history)",
			warn: true,
			fix:  "without it the global scope has no times or day headings, since only commands run since zhist was set up have a record; setopt extended_history",
		})
	}
	if !on("hist_save_by_copy") {
		checks = append(checks, check{
			what: "zsh rewrites $HISTFILE through a copy (hist_save_by_copy)",
			warn: true,
			fix:  "without it zsh rewrites the file in place, which zhist gc waits out or may read halfway; setopt hist_save_by_copy",
		})
	}

	if recPath, err := records.Path(); err != nil {
		checks = append(checks, check{what: "the records' place is known", fix: err.Error()})
	} else {
		checks = append(checks, recordsCheck(recPath))
	}

	ct := os.Getenv("COLORTERM")
	checks = append(checks, check{
		what: "the terminal has 24-bit color (COLORTERM is truecolor)",
		ok:   ct == "truecolor" || ct == "24bit",
		warn: true,
		fix:  "the search colors with 24-bit colors; without them they come out wrong",
	})
	checks = append(checks, configCheck())
	if c := flowControlCheck(); c != nil {
		checks = append(checks, *c)
	}
	return checks
}

// flowControlCheck warns of ctrl+s or ctrl+q given to a key in the config:
// the terminal's flow control often takes them before they reach zhist.
func flowControlCheck() *check {
	path, err := config.Path()
	if err != nil {
		return nil
	}
	c, err := config.Load(path)
	if err != nil {
		return nil
	}
	var taken []string
	flow := func(place string, keys []string) {
		for _, k := range keys {
			if k == "ctrl+s" || k == "ctrl+q" {
				taken = append(taken, place+": "+k)
			}
		}
	}
	vim := c.Controls.Vim.Keys
	for section, keys := range map[string]map[string][]string{"controls.keys": c.Controls.Keys, "controls.vim.keys.insert": vim.Insert, "controls.vim.keys.normal": vim.Normal} {
		for action, ks := range keys {
			flow(section+"."+action, ks)
		}
	}
	if vim.ToNormal != nil {
		flow("controls.vim.keys.to_normal", *vim.ToNormal)
	}
	if len(taken) == 0 {
		return nil
	}
	slices.Sort(taken)
	return &check{
		what: "the config's keys reach zhist",
		warn: true,
		fix:  strings.Join(taken, ", ") + ": the terminal's flow control (stty ixon) often takes ctrl+s and ctrl+q; stty -ixon frees them",
	}
}

// configCheck checks the config file, which is fine when it is not there.
func configCheck() check {
	path, err := config.Path()
	if err != nil {
		return check{what: "the config file's place is known", fix: err.Error()}
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return check{what: "no config file at " + path + ": the defaults are used", ok: true}
	}
	if _, err := loadLook(); err != nil {
		return check{what: "the config file " + path + " is valid", fix: strings.TrimPrefix(err.Error(), path+": ")}
	}
	return check{what: "the config file " + path + " is valid", ok: true}
}

// recordsCheck checks that the records and their lock file can be read and
// written, and that only their owner can.
func recordsCheck(path string) check {
	c := check{what: "the records " + path + " can be read and written, by their owner only"}
	for _, f := range []string{path, filepath.Join(filepath.Dir(path), "records.lock")} {
		fi, err := os.Stat(f)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			c.fix = err.Error()
			return c
		}
		if perm := fi.Mode().Perm(); perm&0o077 != 0 || perm&0o600 != 0o600 {
			c.fix = fmt.Sprintf("%s is %04o; chmod 600 %s", filepath.Base(f), perm, f)
			return c
		}
		h, err := os.OpenFile(f, os.O_RDWR, 0)
		if err != nil {
			c.fix = err.Error()
			return c
		}
		if err := h.Close(); err != nil {
			c.fix = err.Error()
			return c
		}
	}
	// A file still to make, the records or the lock, needs its directory
	// writable
	_, recErr := os.Stat(path)
	_, lockErr := os.Stat(filepath.Join(filepath.Dir(path), "records.lock"))
	if os.IsNotExist(lockErr) && !os.IsNotExist(recErr) {
		if err := writable(filepath.Dir(path)); err != nil {
			c.fix = "the lock file cannot be made: " + err.Error()
			return c
		}
	}
	if os.IsNotExist(recErr) {
		dir := filepath.Dir(path)
		for ; dir != "/" && dir != "."; dir = filepath.Dir(dir) {
			if _, err := os.Stat(dir); err == nil {
				break
			}
		}
		if err := writable(dir); err != nil {
			c.fix = "they cannot be made: " + err.Error()
			return c
		}
		c.what = "the records " + path + " can be made (none yet)"
	}
	c.ok = true
	return c
}

// writable reports whether a file can be made in dir.
func writable(dir string) error {
	f, err := os.CreateTemp(dir, ".zhist-doctor-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}
