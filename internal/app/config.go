package app

import (
	"path/filepath"
	"strings"

	"github.com/babarot/zsh-history/internal/config"
	"github.com/babarot/zsh-history/internal/search"
)

// loadLook is the look the config file gives. With an error it is still a
// look to use: the default where the file is wrong, or all of it when the
// file cannot be read.
func loadLook() (search.Look, error) {
	look, _, err := loadUI()
	return look, err
}

// loadUI is the look and whether the mouse is on, as the config file gives
// them, with the defaults where it is wrong.
func loadUI() (search.Look, bool, error) {
	path, err := config.Path()
	if err != nil {
		return search.DefaultLook, true, err
	}
	c, err := config.Load(path)
	if err != nil {
		return search.DefaultLook, true, err
	}
	mouse := c.UI.Mouse == nil || *c.UI.Mouse
	look, err := search.LookFrom(c.UI)
	if err != nil {
		return look, mouse, &configError{path: path, err: err}
	}
	return look, mouse, nil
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
