# ADR-003: The search takes the shell's unsettled run without recording it

## Status

Accepted

## Context

The record hook writes only commands zsh saved to `$HISTFILE` ([ADR-002](002-histfile-is-the-only-source-of-command-text.md)), and it can tell that a command was saved only once the next command shows the number was not taken back: at the prompt after a command, a line zsh will not save (one starting with a space, one another `zshaddhistory` hook refused) is still in `$history` like any other, and the hook cannot see what other hooks returned. So each run is appended one command late, and the last command of a shell never is ([record.zsh](../../internal/zsh/record.zsh)).

Until it is appended, the command the shell ran last has no record of where it ran. In the `dir` and `repo` scopes it does not come first, or comes after every recorded command when it was never run there before: `^R` right after a command shows the one before it at the top.

Other history tools write at once (atuin in `preexec`, zsh-histdb and hishtory in `zshaddhistory`, McFly at the next prompt), but they keep the command text in their own store and decide by their own rules what to keep. zhist keeps `$HISTFILE` as the only source of command text, and so has to follow what zsh saved.

## Decision

- The record hook keeps settling each run one command late, as it does. Nothing writes a run to `records.tsv` before then.
- The search widget passes the run the hook noted and has not settled, as a `c` line, to `zhist search`. The search adds it to the records it read, in memory, and never writes it.
- The pending run only adds a place and an exit status to a command `$HISTFILE` holds. A command zsh did not save has no text in `$HISTFILE`, so its pending run matches nothing and shows nowhere. The search takes only a run from it, never a hide.
- The pending run is added whatever the time the search shows the history as of, since it is the shell's own last command.
- This is not the shell's in-memory history passed in place of `$HISTFILE`, which [ADR-002](002-histfile-is-the-only-source-of-command-text.md) rejects: the pending run carries no text the search uses, so `$HISTFILE` stays the only source of text, and the hook has already applied `HISTORY_IGNORE` to it.

Rejected:

- Write the run to `records.tsv` at once, as the other tools do. Refusals by other hooks cannot be seen, so the records would hold runs of commands zsh never saved, against ADR-002.
- Write at once and append a line taking the run back when it turns out not saved. A new kind of line needs a new format version under [ADR-001](001-records-gain-columns-only-at-the-end.md), and an older `zhist gc` drops it as damaged.
- Read the end of `$HISTFILE` at each prompt to see whether zsh saved the command. It reads a file at every prompt, has to parse `extended_history` in zsh, and mixes with lines other shells append under `share_history`.

## Consequences

- Only `^R` in the shell that ran the command sees its pending run. `zhist list`, and the search in other shells, see it once the next command settles it.
- What the widget passes is a `c` line of `records.tsv`; a change to that line's shape reaches it too, and it follows ADR-001.
- A shell started with an older init passes nothing, and an older `zhist` ignores what a newer init passes: either way the search is as before.
- When another hook refused a line with the same text as a command saved earlier, the search shows that command as run where the refused line was, until the next command. It is in memory only. A line hist_ignore_space kept out does not do this: `$history` keeps its leading space, so it matches no saved command.

## Not decided here

- Whether `zhist list` should take a pending run as well.
