# zsh-history

Search your zsh history in place, on the command line, and narrow it down to the commands you ran in the directory or the git repository you are in.

Press `^R`, and `zhist` opens your history under the prompt, newest first:

- words narrow it to the commands holding them all, with the matches set off
- each command shows when and where it last ran, under the day it ran, in the colors of its syntax
- `^R` again shows the scopes, `global`, `dir` and `repo`, and pressed once more goes to the next: the commands run in this directory, or anywhere in this repository, its worktrees included
- `Enter` puts the command on the line, without running it; `^X` hides it from the search for good
- an optional vim mode, with motions, operators and text objects on the query, and the mouse
- nine themes, dark and light, and keys you can change

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/demo-light.gif" />
  <img src="docs/demo.gif" alt="zhist over a made-up history: narrowing it by words, going to the repository's scope, and putting a command on the line" />
</picture>

zhist reads `$HISTFILE` as zsh writes it, and never writes it. Where each command ran is kept beside it, in a file of its own, by a hook in your shell.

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

Or take a binary from the [releases](https://github.com/babarot/zsh-history/releases), for Linux and macOS.

Then add this to your `.zshrc`, after anything that sets `HISTFILE` or the history options:

```zsh
eval "$(zhist init zsh)"
```

A plugin manager can load `zsh-history.plugin.zsh` from this repository instead, which does the same when `zhist` is in your `PATH`.

zhist needs a terminal with 24-bit color, and zsh saving each command as it runs, which `setopt share_history`, `inc_append_history` or `inc_append_history_time` does. With `setopt extended_history`, `$HISTFILE` says when each command ran, so that the history from before zhist was set up has times too. `zhist doctor` checks all of this.

## Verifying a release

Each archive of a release, and its checksums file, comes with a [build provenance attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds) made by the release workflow. Check that an archive you downloaded was built by that workflow from this repository with the [GitHub CLI](https://cli.github.com/manual/gh_attestation_verify):

```sh
gh attestation verify zhist_Linux_x86_64.tar.gz \
  --repo babarot/zsh-history \
  --signer-workflow babarot/zsh-history/.github/workflows/release.yaml \
  --source-ref refs/heads/main
```

A checksum taken from the same release only shows that the download matches that release; the attestation also shows that the archive was built by this repository's release workflow, not uploaded from somewhere else. Releases before the first one with attestations have none.

## Scopes

| Scope | Commands |
|---|---|
| `global` | every command in `$HISTFILE`, the last run first |
| `dir` | those run in this directory, the last one first |
| `repo` | those run anywhere in this repository, its clones and worktrees included, the last one first |

The search shows each scope as of this shell's last prompt, as zsh's own history is with `share_history`: what other shells ran since comes once this shell has run a command line, even an empty one. So in a terminal split into panes, the last command run in this pane comes first, not one just run in another.

In `dir` and `repo`, the commands zhist has no record of, such as those from before it was set up, come after, dimmed. `ui.unrecorded: hide` in the [config](#config) leaves them out, while any command run there matches what you typed. `controls.start_scope: repo` in the [config](#config) opens `^R` in `repo` in a repository, with `origin` or not, and in `global` elsewhere. A repository is named by its `origin`, as `github.com/owner/name`, so that its clones and worktrees are one; one without `origin` is named by its path.

A command whose last run in the scope failed shows its exit status after it, as `make test  exit 2`, so the same command can show it in one scope and not in another. A command stopped with `^C` or `^Z` does not count as failed, nor does one run before zhist recorded exit statuses. `ui.failed: false` in the [config](#config) leaves it out.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/scopes-light.gif" />
  <img src="docs/scopes.gif" alt="In a worktree: ^R shows the scopes and goes from global to dir, this worktree, and to repo, the whole repository" />
</picture>

## Keys

| Key | |
|---|---|
| typing, paste | narrow by words; a word with upper case matches case |
| `↑` `↓`, `^P` `^N` | select |
| `PageUp` `PageDown` | select a page up or down |
| `Enter` | put the command on the line, without running it |
| `^R` | show the scopes; pressed again while they show, go to the next |
| `^X` | hide the command from the search, for good |
| `Esc`, `^C` | give the line back as it was |
| `←` `→` `^B` `^F`, `alt+b` `alt+f`, `Home` `End` `^A` `^E` | move in the query by a character, a word, or to an end |
| `Backspace` `Delete`, `^W` `alt+d`, `^U` `^K` | delete a character, a word, or to an end |

The keys can be changed in the [config](#config).

### Vim mode

With `controls.vim.enabled: true` in the config, the search opens in insert, where the keys are the same but `Esc` goes to normal; `controls.vim.start: normal` opens it in normal. Normal moves the list and edits the query as vim does:

| Key | |
|---|---|
| `j` `k`, `gg` `G`, `^F` `^B` | select, the first or the last, a page |
| `h` `l` `w` `b` `e` `W` `B` `E` `0` `^` `$` `f` `t` `F` `T` `;` `,` | move in the query, with counts |
| `d` `c` `y` and a motion, `dd` `cc` `yy` `D` `C` | delete, change, yank |
| `iw` `aw` `iW` `aW`, `i"` `a"` and the other quotes, `i(` `a(` and the other brackets | text objects |
| `x` `X` `s` `S` `r` `~` `p` `P` `u` `.` | edit, put, undo, repeat |
| `i` `a` `I` `A` | insert |
| `v` `V` | select a part of the query, or all of it |
| `Enter`, `^R`, `^X` | as in insert |
| `Esc` | give the line back |

There is no redo, since `^R` is the scope. The help row starts with the mode, `vim: insert`, `vim: normal` or `vim: visual`, and the cursor is a bar in insert and a block in normal and visual; `controls.vim.indicator` and `controls.vim.cursor_style` in the [config](#config) change both.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/vim-light.gif" />
  <img src="docs/vim.gif" alt="Vim mode: j and k on the list, then daW, cw, u and a visual selection on the query" />
</picture>

### Mouse

A click selects a command, and a click on the selected one puts it on the line. The wheel moves the selection, a click on the scope shows the scopes or goes to the one clicked, and a click on the row that says how many more pages there. While the search is open the terminal sends the mouse to it, so selecting text takes the key your terminal uses to get past that, often shift or option. `controls.mouse: false` leaves the mouse to the terminal.

## Config

`~/.config/zhist/config.yaml` (under `$XDG_CONFIG_HOME` when it is set, or the file `$ZHIST_CONFIG` names) sets how the search looks, under `ui`, and how it is driven, under `controls`. Every key is optional, and a change shows from the next `^R`.

```yaml
ui:
  theme:                 # one for each background, both written; the terminal says which
    light: tokyonight-day # tokyonight-day, catppuccin-latte, alucard or gruvbox-light
    dark: tokyonight      # tokyonight, catppuccin, dracula, nord or gruvbox
                         # or one theme for any background, as theme: nord
  syntax: ""             # whose syntax colors: "" for the theme's, another theme, or none
  match: background      # how matches show: background, color or underline
  columns: [place, time] # what the right column shows, in order; [] for nothing
  day_headings: true     # divide the list into days
  cursor_row: true       # paint the selected row
  failed: true           # show exit N after a command whose last run in the scope failed
  scopes: menu           # menu: ^R shows the scopes, again goes to the next, as zsh's menu completion
                         # name: ^R goes to the next at once; tabs: the scopes always show
  unrecorded: dim        # the commands with no record in dir and repo: dim, after the others,
                         # or hide, while any run there matches
controls:
  start_scope: global    # the scope ^R opens in: global, dir or repo
                         # (repo opens in global outside a repository)
  mouse: true            # take the mouse while the search is open
  vim:
    enabled: false       # vim mode
    start: insert        # the mode the search opens in: insert or normal
    indicator:           # how the mode shows
      style: label       # text (NORMAL), badge (NORMAL on its color), label (vim: normal)
                         # or statusline (-- NORMAL --)
      show_insert: true  # show insert too, not only normal and visual
      place: help        # where: help (before the keys), title (after the counts)
                         # or scope (before the scope)
      color: per_mode    # per_mode: each mode its own color; fixed: the scope's color
    cursor_style:        # the cursor's shape: block, bar, underline, or keep the terminal's
      insert: bar
      normal: block      # in normal and visual
```

With a pair, each `^R` asks the terminal its background color (OSC 11). When the terminal does not say, as Herdr does not, nor tmux unless the terminal outside it told it, the dark theme of the pair is used. One theme is used as it is, and nothing is asked.

`controls.keys` changes the keys of actions in the default mode, and in vim's insert too. `controls.vim.keys` changes those of vim: `insert` writes over `controls.keys` in insert only, `normal` gives the keys of normal and visual, and `to_normal` the keys that leave insert and visual for normal. A list replaces the keys of its action, `[]` leaves it on no key, and a key you write is taken from any action you did not write that had it by default:

```yaml
controls:
  keys:
    down: [down, ctrl+n, tab]
    hide: [ctrl+d]
  vim:
    keys:
      to_normal: [ctrl+o]  # leave insert with ctrl+o rather than esc
      normal:
        down: [j, down, tab]
```

A key works only in the modes whose section has it: to have `tab` move down in both insert and normal, as above, write it in `controls.keys` (or `insert`) and in `normal`. Insert's keys are what `controls.keys` would give with `insert`'s actions written there, so one key on two actions of the two is an error. The keys of `to_normal` are not taken from other actions, nor others from them: `esc` leaves insert and visual, and still cancels in normal.

<details>
<summary>The actions and their default keys</summary>

```yaml
controls:
  keys:                  # the default mode, and vim's insert unless insert writes them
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
      to_normal: [esc]   # leave insert and visual for normal
      insert: {}         # the actions of controls.keys, in insert only
      normal:            # normal and visual
        accept: [enter]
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

</details>

Keys are named as `enter`, `esc`, `tab`, `space`, `up`, `pgup`, `f1`, `ctrl+r`, `alt+b`, or a character. A key that types text cannot be given to an action of the default mode or insert, nor to `to_normal`, nor one of vim's grammar (its motions, operators and edits, which keep their keys) to an action of normal or to `to_normal`.

A key or value zhist does not know is an error: the search still opens, with the defaults where the file is wrong, and says what is wrong in its title. When the keys have an error, or the file cannot be read, all keys are the defaults but hide is on no key, so that a key you moved it off does not hide a command. `zhist doctor` checks the file.

## Commands

```sh
zhist init zsh                # the code for .zshrc
zhist init zsh --bind '^X^R'  # bound to another key; --no-bind binds none
zhist init zsh --no-record    # without the hook that records where commands run
zhist list --scope repo       # the history of this repository, as text
zhist list --scope dir --query 'git log' --format tsv
zhist list --scope repo --unrecorded hide  # without the commands with no record
zhist gc                      # drop the records of commands gone from $HISTFILE
zhist doctor                  # check the setup
```

`zhist` in your shell is a function that `zhist init zsh` defines: it passes `$HISTFILE`, which zsh does not export, and the repository you are in.

## What is recorded

For each command zsh saves to `$HISTFILE`, the hook appends a line to `${XDG_DATA_HOME:-~/.local/share}/zhist/records.tsv`: the time, a hash of the command, the directory, the repository and the exit status. The file holds no command text and is readable by you only. It grows with each command run; `zhist gc` drops the records of commands that are gone from `$HISTFILE`, keeping the newest run of each command in each place, and keeps the file before as `records.tsv.bak`. A command hidden with `^X` is recorded by its hash too, so that it stays hidden when it is run again.

A command zsh does not save, such as one starting with a space, one `HISTORY_IGNORE` matches, or one another hook refuses, is not recorded either. Since a command is recorded once the next one shows zsh saved it, the last command of a shell is not recorded. Until then, `^R` in that shell counts it as run where it was, so it comes first in `dir` and `repo` right away.

## Troubleshooting

`zhist doctor` checks the shell's options, the hook, the key binding, the records and the config, and says what to do about each problem.

- Nothing in `dir` or `repo`: only commands run since zhist was set up have a place; the rest come after, dimmed.
- The colors are wrong: the terminal needs 24-bit color (`COLORTERM=truecolor`).
- `alt+b` and the like type a character: the terminal has to send option or alt as escape, such as `macos-option-as-alt` in Ghostty or "Use Option as Meta key" in Terminal.app.
- A key given `ctrl+s` or `ctrl+q` does nothing: the terminal's flow control takes them; `stty -ixon` frees them.

## Upgrading from the old zsh-history

The version before this rewrite kept the history in SQLite; it is at the tag [`legacy`](https://github.com/babarot/zsh-history/tree/legacy). zhist reads `$HISTFILE` instead and imports nothing from the old database: remove the old plugin from your `.zshrc` and set zhist up as above. The places of commands are known from then on.

## Development

The tasks are in `mise.toml`: `mise tasks` lists them, and `mise run test`, `mise run lint` and `mise run vuln` are what CI runs. The tests that run zsh are skipped without it, unless `ZHIST_TEST_ZSH` is set, as CI does. `mise run demo` records the GIFs in `docs` with [VHS](https://github.com/charmbracelet/vhs) in Docker, in a made-up home (`demo/recording`), each on a dark terminal and on a light one. How the packages depend on each other is in [docs/architecture.md](docs/architecture.md).

## License

[MIT](LICENSE)
