package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/babarot/zsh-history/internal/config"
	"github.com/babarot/zsh-history/internal/history"
	"github.com/babarot/zsh-history/internal/search"
)

// loadLook is the look the config file gives. With an error it is still a
// look to use: the default where the file is wrong, or all of it when the
// file cannot be read.
func loadLook() (search.Look, error) {
	u, err := loadUI()
	return u.look, err
}

// ui is what the config's ui gives the search.
type ui struct {
	look               search.Look
	vimLook            search.VimLook
	mouse, vim, normal bool
	keys               search.Keymap
	// start is the scope the search opens in, as controls.start_scope
	start history.Scope
}

// loadUI is the config's ui, with the defaults where it is wrong.
func loadUI() (ui, error) {
	u := ui{look: search.DefaultLook, vimLook: search.DefaultVimLook, mouse: true, keys: search.DefaultKeys()}
	path, err := config.Path()
	if err != nil {
		u.keys = search.KeysWithoutHide()
		return u, err
	}
	c, err := config.Load(path)
	if err != nil {
		// A file that cannot be read has keys that cannot be known: hide
		// may have been moved elsewhere
		u.keys = search.KeysWithoutHide()
		return u, err
	}
	u.mouse = c.Controls.Mouse == nil || *c.Controls.Mouse
	var startErr, vimErr, keysErr error
	if s := c.Controls.StartScope; s != "" {
		if u.start, startErr = history.ParseScope(s); startErr != nil {
			startErr = fmt.Errorf("controls.start_scope: unknown value %q (global, dir, repo)", s)
		}
	}
	u.vim, u.normal, u.vimLook, vimErr = search.VimFrom(c.Controls.Vim)
	u.keys, keysErr = search.KeysFrom(c.Controls.Keys, c.Controls.Vim.Keys)
	u.look, err = search.LookFrom(c.UI)
	if err = errors.Join(err, startErr, vimErr, keysErr); err != nil {
		return u, &configError{path: path, err: err}
	}
	return u, nil
}

// shortConfigError is err for the search's title, which has little room:
// the file's name rather than its path, which zhist doctor gives.
func shortConfigError(err error) string {
	path, perr := config.Path()
	if perr != nil {
		return "config: " + err.Error()
	}
	if msg, ok := strings.CutPrefix(err.Error(), path+": "); ok {
		return filepath.Base(path) + ": " + msg
	}
	return "config: " + err.Error()
}

// configError is a value the config file gives that zhist does not know,
// with the file's path.
type configError struct {
	path string
	err  error
}

func (e *configError) Error() string { return e.path + ": " + e.err.Error() }
func (e *configError) Unwrap() error { return e.err }

// startScope is the scope the search opens in: start, but global for repo
// outside a repository, where repo would have no command run in it.
func startScope(start history.Scope, where history.Where) history.Scope {
	if start == history.Repo && where.Repo == "" {
		return history.Global
	}
	return start
}
