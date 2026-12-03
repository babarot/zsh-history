# ADR-001: Records gain columns only at the end, and every zhist keeps those it does not know

## Status

Accepted

## Context

`records.tsv` is a file zhist owns and keeps for good: the zsh hook appends a line for each command, `zhist gc` reads it whole and writes it again, and the search reads it at each start. It carries a version on its first line, but that line is written only when the file is made, so an existing file keeps the version it was made with whatever writes to it later.

The records were to gain the exit status of each command, and more columns may follow. Several versions of zhist meet the same file:

- a shell started before an upgrade keeps the hook it loaded, and appends lines of the older shape until it exits;
- a zhist rolled back reads lines a newer one wrote;
- `zhist gc` rewrites the whole file, so a zhist that drops what it does not understand loses it for good, its backup aside.

Up to v0.4.0, a `c` line had to have exactly five columns and an `h` line exactly three; anything else was not a record, and `zhist gc` dropped it.

## Decision

The rules for the shape of [records.tsv](../../internal/records/records.go), from this ADR on:

- A kind of line gains columns only at its end. A column keeps its place and its meaning once written.
- The first columns of each kind are required: time and hash, and for `c` also the directory and the repository. A column after those may be missing or empty, and either means not known. A reader never takes a missing column for a value, such as status 0.
- A reader takes a line with more columns than it knows as a record. It keeps the columns after those it knows as they are, and `zhist gc` writes them back after its own. Only empty columns at the end of a line may be dropped.
- The version on the first line goes up only for a change these rules cannot take: a column whose meaning changes, or a new kind of line. A new kind of line cannot be told from a damaged one, which `zhist gc` drops.
- The exit status is the sixth column of `c`, the `$?` the precmd hooks see after the command line, written as zsh gives it. zhist does not read meaning into it, such as a signal.
- A record written before a column existed is never filled in afterwards. `zhist gc` writes it back with the columns it had.

[records_test.go](../../internal/records/records_test.go) and [write_test.go](../../internal/records/write_test.go) hold these rules: lines without status, with an empty one, and with columns after it, are read and written back as they were.

## Alternatives

- Raise the version for each new column. The version line is written only when the file is made, so an existing file would mix lines of two versions under the old number, and keep stopping nothing until something rewrote it. A raised version also makes an older zhist refuse the file whole, so a rollback leaves the search unusable, not only blind to the new column.
- Fill the new column into the existing records (status 0). It writes down what is not known as a fact, and once `zhist gc` has written it, it cannot be told from a real 0.
- Name each column (`s=0`). The order of columns would no longer matter, but a column is only ever added at the end, so the names buy nothing, and they are written again on every line of a file that grows with each command.

## Consequences

- zhist from v0.4.0 and before still reads only five-column `c` lines. Rolled back to one of them, it does not see the records with a status, and its `zhist gc` drops them. This holds once: a zhist from this ADR on keeps the columns it does not know.
- Code that reads a column after the first ones has to handle it missing. A feature that treats an unknown status as success or failure decides so itself, where it reads it.
- A column that needs a tab, a newline or a backslash is escaped as the directory and the repository are, and says so when it is added.

## Not decided here

- How the search or `zhist list` shows or filters by exit status.
- Whether `zhist gc` should treat runs by their status, such as dropping commands that never succeeded.
