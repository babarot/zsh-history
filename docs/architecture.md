# Architecture

The packages are layered: a package imports only from lower layers, and only the outside modules listed for it. `arch_test.go` checks every import against this table. To change it, edit the table there and run `go test -run TestArchitectureDoc -update`.

<!-- layers:start -->
| Layer | Package | Does | May import | Outside modules |
|---|---|---|---|---|
| 0 | `internal/version` | The release version, which tagpr updates | - | - |
| 0 | `internal/hash` | The hash of a command's text, the same in Go and in zsh | - | - |
| 0 | `internal/histfile` | The commands in $HISTFILE, read as zsh reads them back | - | - |
| 0 | `internal/records` | The records of where each command was run and which are hidden | - | - |
| 0 | `internal/config` | The config file, ~/.config/zhist/config.yaml, read as written | - | `github.com/goccy/go-yaml` |
| 1 | `internal/zsh` | The zsh code zhist init zsh prints | `internal/hash` | - |
| 1 | `internal/history` | The commands of $HISTFILE with their records, narrowed to a scope and a query | `internal/hash`, `internal/records` | - |
| 2 | `internal/search` | The search the zsh widget shows: its state, and the frames that tell ZLE what to show | `internal/config`, `internal/history`, `internal/records` | `charm.land/bubbletea/v2`, `github.com/charmbracelet/ultraviolet`, `github.com/charmbracelet/x/ansi`, `golang.org/x/text` |
| 3 | `internal/app` | Putting it together: commands and flags, and what each command runs with | `internal/config`, `internal/hash`, `internal/histfile`, `internal/history`, `internal/records`, `internal/search`, `internal/version`, `internal/zsh` | `github.com/spf13/cobra` |
| 4 | `cmd/zhist` | The zhist command: calls app.Run | `internal/app` | - |
| 4 | `demo/recording` | The home the README's recording runs in: made-up repositories, history and records | `internal/hash`, `internal/records` | - |

Packages only some may use:

| Package | Only in |
|---|---|
| `net` | no package yet |
| `net/http` | no package yet |
| `os/exec` | `demo/recording` |
| `syscall` | `internal/histfile`, `internal/records` |
<!-- layers:end -->
