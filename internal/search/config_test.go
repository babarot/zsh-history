package search

import (
	"slices"
	"strings"
	"testing"

	"github.com/babarot/zsh-history/internal/config"
)

func TestLookFrom(t *testing.T) {
	no := false
	cols := []string{"time", "place"}
	l, err := LookFrom(config.UI{Theme: "nord", Syntax: "none", Match: "color", Columns: &cols, DayHeadings: &no, Scopes: "tabs", Unrecorded: "hide"})
	if err != nil {
		t.Fatal(err)
	}
	if l.Theme != "nord" || l.Syntax != "none" || l.Match != "color" || !slices.Equal(l.Columns, cols) || l.DayHeadings || !l.CursorRow || l.Scopes != "tabs" || l.Unrecorded != "hide" {
		t.Errorf("%+v", l)
	}
	if l, _ := LookFrom(config.UI{Failed: &no}); l.Failed {
		t.Error("failed: false still shows exit N")
	}
	// Nothing set: the default
	if l, err := LookFrom(config.UI{}); err != nil || l.Theme != DefaultLook.Theme || !l.DayHeadings || !l.Failed || !slices.Equal(l.Columns, DefaultLook.Columns) {
		t.Errorf("empty: %+v %v", l, err)
	}
	// An empty list shows no column
	none := []string{}
	if l, _ := LookFrom(config.UI{Columns: &none}); l.Columns == nil || len(l.Columns) != 0 {
		t.Errorf("no columns: %+v", l.Columns)
	}
}

func TestLookFromErrors(t *testing.T) {
	bad := []string{"place", "count", "place"}
	l, err := LookFrom(config.UI{Theme: "solarized", Match: "backdrop", Columns: &bad, Scopes: "nord", Unrecorded: "show"})
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{`ui.theme: unknown value "solarized" (alucard, catppuccin, catppuccin-latte, dracula, gruvbox, gruvbox-light, nord, tokyonight, tokyonight-day)`, `ui.match: unknown value "backdrop"`, `ui.columns: unknown value "count"`, `ui.columns: "place" twice`, `ui.scopes`, `ui.unrecorded: unknown value "show" (dim, hide)`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%v: no %q", err, want)
		}
	}
	// The rest is still made, with defaults where it was wrong
	if l.Theme != DefaultLook.Theme || l.Match != DefaultLook.Match || l.Unrecorded != "dim" || !slices.Equal(l.Columns, []string{"place"}) {
		t.Errorf("%+v", l)
	}
}
