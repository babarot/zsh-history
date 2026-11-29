# zsh-history

Search your zsh history in place, on the command line, and narrow it down to the commands you ran in the directory or the git repository you are in.

Press `^R`, and the history opens under your prompt, newest first. Type words to keep the commands holding them all; `^R` again shows the scopes, and pressed once more narrows to the commands run where you are:

- `global`: every command in `$HISTFILE`, the last run first
- `dir`: those run in this directory, the last one first
- `repo`: those run anywhere in this repository, its worktrees included, the last one first

In `dir` and `repo`, the commands zhist has no record of, such as those from before it was set up, come after, dimmed.

Each command shows when and where it last ran, and the list is divided into days. With `setopt extended_history`, `$HISTFILE` says when each command ran, so that `global` has times and days from the start, also for the commands from before zhist was set up.

zhist reads `$HISTFILE` as zsh writes it and never writes it. Where each command ran is kept beside it, in a file of its own, by a hook in your shell.

## Install

With [Homebrew](https://brew.sh/):

```sh
brew install babarot/tap/zhist
```

With [Nix](https://nixos.org/):

```sh
nix profile install github:babarot/nur-packages#zhist
```

With Go:

```sh
go install github.com/babarot/zsh-history/cmd/zhist@latest
```

Or take a binary from the [releases](https://github.com/babarot/zsh-history/releases).

Then add this to your `.zshrc`, after anything that sets `HISTFILE` or the history options:

```zsh
eval "$(zhist init zsh)"
```

A plugin manager can load `zsh-history.plugin.zsh` from this repository instead, which does the same when `zhist` is in your `PATH`.

zhist needs zsh to save each command as it runs, which `setopt share_history`, `inc_append_history` or `inc_append_history_time` does. `zhist doctor` checks that and the rest of the setup.

## Keys

| Key | |
|---|---|
| typing, paste | narrow by words; a word with upper case matches case |
| `↑` `↓`, `^P` `^N` | select |
| `PageUp` `PageDown` | select a page up or down |
| `Enter` | put the command on the line, without running it |
| `^R` | show `global`, `dir` and `repo`; pressed again while they show, go to the next. The key that opened the search, again |
| `^X` | hide the command from the search, for good |
| `Esc`, `^C` | give the line back as it was |
| `←` `→` `^B` `^F`, `alt+b` `alt+f`, `Home` `End` `^A` `^E` | move in the query by a character, a word, or to an end |
| `Backspace` `Delete`, `^W` `alt+d`, `^U` `^K` | delete a character, a word, or to an end |

With `controls.vim.enabled: true` in the config, the search opens in insert (or in normal, with `controls.vim.start: normal`), where the keys are the same but `Esc` goes to normal. Normal moves the list with `j` `k`, `gg` `G` and `^B` `^F`, and edits the query as vim does: motions (`h` `l` `w` `b` `e` `W` `B` `E` `0` `^` `$` `f` `t` `F` `T` `;` `,`), operators with them (`d` `c` `y`, `dd` `cc` `yy`, `D` `C`), text objects (`iw` `aw` `iW` `aW`, quotes and brackets), `x` `X` `s` `S` `r` `~` `p` `P` `u` `.`, counts, and `i` `a` `I` `A` to insert. `v` and `V` select a part of the query or all of it. `Esc` in normal cancels the search; `Enter`, `^R` and `^X` work in every mode. There is no redo, since `^R` is the scope.

With the mouse, a click selects a command and a click on the selected one puts it on the line; the wheel moves the selection, a click on the scope changes it, and a click on the row that says how many more pages there. While the search is open the terminal sends the mouse to it, so selecting text takes the key your terminal uses to get past that, often shift or option.

## Config

`~/.config/zhist/config.yaml` (under `$XDG_CONFIG_HOME` when it is set, or the file `$ZHIST_CONFIG` names) sets how the search looks, under `ui`, and how it is driven, under `controls`. Every key is optional; a change shows from the next `^R`.

```yaml
ui:
  theme: tokyonight      # tokyonight, catppuccin, dracula, nord or gruvbox
  syntax: ""             # whose syntax colors: "" for the theme's, another theme, or none
  match: background      # how matched characters show: background, color or underline
  columns: [place, time] # what the right column shows, in order; [] for nothing
  day_headings: true     # divide the list into days
  cursor_row: true       # paint the selected row
  scopes: menu           # menu: ^R shows all three for a moment and goes to the next while they show, as zsh's menu completion; name: ^R goes to the next at once; tabs: all three always
controls:
  mouse: true            # take the mouse while the search is open
  vim:
    enabled: false       # vim mode: insert, normal and visual
    start: insert        # the mode the search opens in: insert or normal
```

`controls.keys` and `controls.vim.keys` change the keys of actions. A list replaces the keys of its action, `[]` leaves it on no key, and a key you write is taken from any action you did not write that had it by default:

```yaml
controls:
  keys:                  # the default mode, and vim's insert
    accept: [enter]
    cancel: [esc, ctrl+c]
    up: [up, ctrl+p]
    down: [down, ctrl+n]
    page_up: [pgup]
    page_down: [pgdown]
    scope: [ctrl+r]
    hide: [ctrl+x]
    left: [left, ctrl+b]
    right: [right, ctrl+f]
    word_left: [alt+b]
    word_right: [alt+f]
    line_start: [home, ctrl+a]
    line_end: [end, ctrl+e]
    delete_back: [backspace]
    delete: [delete]
    delete_word_back: [ctrl+w]
    delete_word: [alt+d]
    delete_to_start: [ctrl+u]
    delete_to_end: [ctrl+k]
  vim:
    keys:
      normal: [esc]      # leave insert and visual for normal
      accept: [enter]    # the rest act in normal and visual
      cancel: [esc, ctrl+c]
      up: [k, up]
      down: [j, down]
      page_up: [ctrl+b, pgup]
      page_down: [ctrl+f, pgdown]
      top: [gg]
      bottom: [G]
      scope: [ctrl+r]
      hide: [ctrl+x]
```

Keys are named as `enter`, `esc`, `tab`, `space`, `up`, `pgup`, `f1`, `ctrl+r`, `alt+b`, or a character. A key that types text cannot be given to an action of the default mode or insert, nor one of vim's grammar (its motions, operators and edits, which keep their keys) to an action of normal. When the keys in the file have an error, all keys are the defaults, but hide is on no key.

A key or value zhist does not know is an error: the search still opens, with the default where the file is wrong, and says what is wrong in its title. `zhist doctor` checks the file.

## Commands

```sh
zhist init zsh                # the code for .zshrc
zhist init zsh --bind '^X^R'  # bound to another key; --no-bind binds none
zhist init zsh --no-record    # without the hook that records where commands run
zhist list --scope repo       # the history of this repository, as text
zhist list --scope dir --query 'git log' --format tsv
zhist gc                      # drop the records of commands gone from $HISTFILE
zhist doctor                  # check the setup
```

`zhist` in your shell is a function that `zhist init zsh` defines: it passes `$HISTFILE`, which zsh does not export, and the repository you are in.

## What is recorded

For each command zsh saves to `$HISTFILE`, the hook appends a line to `${XDG_DATA_HOME:-~/.local/share}/zhist/records.tsv`: the time, a hash of the command, the directory and the repository. The file holds no command text, is readable by you only, and grows with each command run; `zhist gc` drops the records of commands that are gone from `$HISTFILE`, keeping the newest run of each command in each place, and keeps the file before as `records.tsv.bak`.

A command zsh does not save, such as one starting with a space, one `HISTORY_IGNORE` matches, or one another hook refuses, is not recorded either. Since a command is recorded once the next one shows zsh saved it, the last command of a shell is not recorded.

The repository is named by its `origin`, as `github.com/owner/name`, so that its clones and worktrees are one repository; one without `origin` is named by its path.

## Development

The tasks are in `mise.toml`: `mise tasks` lists them, and `mise run test`, `mise run lint` and `mise run vuln` are what CI runs. The tests that run zsh are skipped without it, unless `ZHIST_TEST_ZSH` is set, as CI does. How the packages depend on each other is in [docs/architecture.md](docs/architecture.md).

The version before this rewrite, which kept the history in SQLite, is at the tag [`legacy`](https://github.com/babarot/zsh-history/tree/legacy).

## License

[MIT](LICENSE)
