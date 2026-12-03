# ADR-002: $HISTFILE is the only source of command text, and zhist records only where commands ran

## Status

Accepted

This records a decision made when zhist was rewritten, before v0.1.0, and kept since.

## Context

The version before the rewrite kept the history in SQLite of its own, as atuin and other history tools do. A tool that owns the history decides what is kept, by its own rules, and writes each command at once. Then two histories exist: the tool's, and the `$HISTFILE` that zsh writes and that the rest of the shell reads, such as the up arrow, `fc`, fzf's `^R` and zsh-autosuggestions. They drift apart: a command one keeps the other drops, and a command deleted from one is still in the other.

What zhist adds to zsh's history is where each command was run, and its exit status. zsh has no place for these, so they have to be kept beside `$HISTFILE`, and joined to it.

zsh decides which commands it saves to `$HISTFILE`: `hist_ignore_space`, `HISTORY_IGNORE`, and any `zshaddhistory` hook that refuses a line. A hook of zhist cannot see what the other hooks returned, and at the prompt after a command, a line zsh will not save is still in `$history` like any other. Whether zsh saved a command shows only once the next command has taken its number or not.

## Decision

- `$HISTFILE` is the only source of the text of commands. zhist reads it as zsh writes it ([internal/histfile](../../internal/histfile)) and never writes it.
- zhist keeps, in a file of its own ([internal/records](../../internal/records)), where each command was run and how it exited, and which commands are hidden. A record holds a hash of the command, never its text, and is joined to `$HISTFILE` by that hash.
- The record hook records a command only when zsh saved it to `$HISTFILE`, and so settles each command one command later ([record.zsh](../../internal/zsh/record.zsh)). A command zsh did not save is never recorded. [record_test.go](../../internal/zsh/record_test.go) holds this for lines starting with a space, lines `HISTORY_IGNORE` matches, and lines another hook refuses.
- What the search lists is the commands of `$HISTFILE`. A record whose hash no command of `$HISTFILE` has shows nowhere. `zhist gc` drops such a run once it is no longer new, but keeps every hide, so that a command hidden and later gone from `$HISTFILE` stays hidden when it is run again.

Rejected:

- Keep the history in a store of zhist's own, as the version before and atuin do. Two histories drift apart, and the rest of the shell does not see zhist's.
- Write the places into `$HISTFILE`. zsh writes and rewrites that file itself, with its own locking, and has no field for them.
- Keep the text of commands in the records, and join by text. The records would keep the text of commands zsh never saved, or the user deleted from `$HISTFILE`.
- Join by time alone. Commands run in the same second in several shells cannot be told apart.
- Record each command at once, deciding by zhist's own rules what zsh will save. Refusals by other hooks cannot be seen, so the records would hold commands zsh never saved.
- Pass the shell's in-memory history to zhist in place of `$HISTFILE`. It makes two sources of command text, and has to redo the rules that apply only when zsh writes the file, such as `HISTORY_IGNORE`.

## Consequences

- zhist needs zsh to save each command as it runs (`inc_append_history`, `inc_append_history_time` or `share_history`); without one, the shell's own commands reach `$HISTFILE` only when it exits. `zhist doctor` checks it.
- The last command of a shell is never recorded, and a command has no record until the next one runs.
- Deleting a command from zhist only hides it: it stays in `$HISTFILE`, and the rest of the shell still shows it.
- Commands from before zhist was set up have no place: in `dir` and `repo` they come after the recorded ones, or are left out.
- A short, guessable command can be found from its hash by trying candidates.
- A feature that needs to know of a command before it is settled works from what the shell holds and does not write it, as [ADR-003](003-the-search-takes-the-unsettled-run-without-recording-it.md) does.

## Not decided here

- How the records file is laid out; that is [ADR-001](001-records-gain-columns-only-at-the-end.md).
