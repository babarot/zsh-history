# Changelog

## [v0.1.0](https://github.com/babarot/zsh-history/commits/v0.1.0) - 2026-11-29

The first release of zhist, a rewrite of zsh-history. The version before it, which kept the history in SQLite, is at the tag [`legacy`](https://github.com/babarot/zsh-history/tree/legacy).

- `^R` searches the zsh history in place, under the prompt, newest first, narrowed by the words you type
- The scopes `global`, `dir` and `repo` narrow it to the commands run in this directory, or anywhere in this repository, its worktrees included
- Each command shows when and where it last ran, under the day it ran, in the colors of its syntax
- `^X` hides a command from the search for good
- A vim mode, the mouse, five themes, and keys you can change in `~/.config/zhist/config.yaml`
- `zhist list`, `zhist gc` and `zhist doctor`
- zhist reads `$HISTFILE` as zsh writes it, and never writes it; where each command ran is kept in a file of its own
