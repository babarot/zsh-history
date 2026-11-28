package app

import (
	"github.com/babarot/zsh-history/internal/config"
	"github.com/babarot/zsh-history/internal/search"
)

// loadLook is the look the config file gives. With an error it is still a
// look to use: the default where the file is wrong, or all of it when the
// file cannot be read.
func loadLook() (search.Look, error) {
	path, err := config.Path()
	if err != nil {
		return search.DefaultLook, err
	}
	c, err := config.Load(path)
	if err != nil {
		return search.DefaultLook, err
	}
	look, err := search.LookFrom(c.UI)
	if err != nil {
		return look, &configError{path: path, err: err}
	}
	return look, nil
}

// configError is a value the config file gives that zhist does not know,
// with the file's path.
type configError struct {
	path string
	err  error
}

func (e *configError) Error() string { return e.path + ": " + e.err.Error() }
func (e *configError) Unwrap() error { return e.err }
