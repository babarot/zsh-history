# Changelog

## [v0.6.1](https://github.com/babarot/zsh-history/compare/v0.6.0...v0.6.1) - 2026-12-26

### Bug fixes
- Fix the flaky background test on macOS by @babarot in https://github.com/babarot/zsh-history/pull/70

## [v0.6.0](https://github.com/babarot/zsh-history/compare/v0.5.1...v0.6.0) - 2026-12-19
### New Features
- Follow the terminal's light or dark background by default by @babarot in https://github.com/babarot/zsh-history/pull/61

## [v0.5.1](https://github.com/babarot/zsh-history/compare/v0.5.0...v0.5.1) - 2026-12-05
### Improvements
- Show the command just run in the search before it is recorded by @babarot in https://github.com/babarot/zsh-history/pull/53

## [v0.5.0](https://github.com/babarot/zsh-history/compare/v0.4.0...v0.5.0) - 2026-12-03
### New Features
- Record the exit status of each command by @babarot in https://github.com/babarot/zsh-history/pull/49
- Show the exit status of a command whose last run failed by @babarot in https://github.com/babarot/zsh-history/pull/52

## [v0.4.0](https://github.com/babarot/zsh-history/compare/v0.3.0...v0.4.0) - 2026-12-02
### New Features
- Let ui.unrecorded hide the commands with no record in dir and repo by @babarot in https://github.com/babarot/zsh-history/pull/46
- Let controls.start_scope open the search in dir or repo by @babarot in https://github.com/babarot/zsh-history/pull/48

## [v0.3.0](https://github.com/babarot/zsh-history/compare/v0.2.0...v0.3.0) - 2026-11-29
### New Features
- Name vim mode's keys by the mode they act in by @babarot in https://github.com/babarot/zsh-history/pull/42
### Refactorings
- Wait for the writer to end in the test of a quiet HISTFILE by @babarot in https://github.com/babarot/zsh-history/pull/43
- Fix two widget tests that fail on slow runners by @babarot in https://github.com/babarot/zsh-history/pull/44

## [v0.2.0](https://github.com/babarot/zsh-history/compare/v0.1.0...v0.2.0) - 2026-11-29
### New Features
- Show vim mode's mode from the start by @babarot in https://github.com/babarot/zsh-history/pull/39
### Improvements
- Show the history as of this shell's last prompt by @babarot in https://github.com/babarot/zsh-history/pull/41

## [v0.1.0](https://github.com/babarot/zsh-history/commits/v0.1.0) - 2026-11-29

The first release of zhist, a rewrite of zsh-history. The version before it, which kept the history in SQLite, is at the tag [`legacy`](https://github.com/babarot/zsh-history/tree/legacy).

- `^R` searches the zsh history in place, under the prompt, newest first, narrowed by the words you type
- The scopes `global`, `dir` and `repo` narrow it to the commands run in this directory, or anywhere in this repository, its worktrees included
- Each command shows when and where it last ran, under the day it ran, in the colors of its syntax
- `^X` hides a command from the search for good
- A vim mode, the mouse, five themes, and keys you can change in `~/.config/zhist/config.yaml`
- `zhist list`, `zhist gc` and `zhist doctor`
- zhist reads `$HISTFILE` as zsh writes it, and never writes it; where each command ran is kept in a file of its own
