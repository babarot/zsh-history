# ADR-004: Only the zsh widget talks to the terminal, and zhist search never touches it

## Status

Accepted
Partly replaced by ADR-005

This records a decision made when zhist was rewritten, before v0.1.0, and kept since. The mouse later added questions to the terminal; they went through the widget, within this decision.

## Context

The search shows under the command line while ZLE keeps the line: the query is ZLE's buffer, so `RPROMPT` stays and syntax highlighting plugins color the query. Three ways to draw it were tried before v0.1.0:

- bubbletea's renderer drawing the prompt line as well. It had to expand the last line of `PS1` to draw it again, which runs prompt functions twice, and prompts using `prompt_subst` came out broken.
- bubbletea drawing only the rows, on a terminal it read and wrote beside ZLE. `RPROMPT` went away and the query lost its colors. bubbletea read the answer to a question about the cursor (`ESC[1;<col>R`) as a key, since it is the same bytes as F3 with a modifier.
- ZLE drawing what a Go process tells it, the way that was kept.

A terminal has one stream of input. Whatever reads it gets both the keys the user types and the answers to questions sent to the terminal, in the order they arrive, and cannot hand bytes back. Two readers of the same terminal take bytes from each other: a key meant for ZLE ends up in the other reader, or an answer ends up in ZLE's buffer as text. A terminal also has one set of modes (signal keys, mouse reporting, cursor shape), and whatever changes them has to put them back, also when the search is cancelled or the shell is killed.

## Decision

- The search widget ([widget.zsh](../../internal/zsh/widget.zsh)) is the only part of zhist that reads from or writes to the terminal during a search. It reads the keys, draws through ZLE, and changes and restores the terminal's modes.
- `zhist search` never opens or reads the terminal and never writes to it. It reads messages from the widget and writes frames back, over pipes the widget gives it. Its bubbletea program runs with no input, no output and no renderer ([run.go](../../internal/search/run.go)).
- When the search needs something only the terminal knows, `zhist search` asks for it in a frame. The widget sends the question to the terminal, and the answer comes back with the keys, which the widget passes on as it reads them; `zhist search` reads the answer from them. The widget counts the answers it is owed, and at the end of the search reads and drops those still on their way, so that none reaches ZLE as text. Where the cursor is, for the mouse, is asked this way ([mouse.go](../../internal/search/mouse.go)).
- What the widget changes in the terminal's modes for the search it puts back when the search ends, whether a command was accepted, the search was cancelled or `zhist search` failed.

Rejected:

- Let `zhist search` draw on the terminal itself, the whole line or only the rows. Tried before v0.1.0, as above.
- Let `zhist search` open the terminal only to ask a question and read the answer, while the widget reads the keys. The two readers would take each other's bytes.
- Write the whole search in zsh, with Go only finding the commands. It draws as well as the kept way, but keys, modes and state written in zsh are harder to keep up as features are added.

## Consequences

- A feature that needs to know something about the terminal adds a question the widget sends and an answer `zhist search` reads from the keys. The widget's key reading has to take the answer whole, the answer must not be taken for a key, the widget has to drop it when it comes after the search, and a terminal that never answers must not stop the search.
- Every change to the terminal's modes is made in the widget, with its undo at the end of the search.
- `zhist search` can be tested without a terminal: its input and output are the messages and frames ([internal/search](../../internal/search)).

## Not decided here

- Which questions the search asks the terminal beyond where the cursor is.
