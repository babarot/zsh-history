# ADR-005: The theme follows the background the terminal reports, asked at each search

## Status

Accepted

## Context

The themes come in dark and light palettes, and a theme for one kind of background reads poorly on the other. Users who switch their terminal between light and dark, or use several terminals, would have to edit the config each time. Several ways to learn the background were measured in Rex, Ghostty, tmux 3.8 and Herdr 0.9.5:

- OSC 11 asks the terminal for its background color. Rex and Ghostty answer in about a millisecond. tmux answers only with a color it learned from the terminal outside it, and Herdr does not answer. Rex answers only in a pane whose owning app has given it colors.
- `CSI ? 996 n` asks whether the terminal is dark or light. Ghostty answered with the system's appearance, not its own background; tmux and Herdr answered dark on a light terminal.
- The system's appearance (macOS's `AppleInterfaceStyle`) is not the terminal's colors when the terminal keeps its own, and over SSH it is the remote machine's.
- `COLORFGBG` is set by few terminals, and only when they start.

A terminal that does not answer OSC 11 gives no sign of it, so waiting for the answer alone costs a timeout at every search where it matters most. bat, delta (through terminal-colorsaurus), lipgloss and helix send DA1 right after OSC 11, and neovim sends DSR: every terminal answers these, and in order, so an answer to them coming first means no answer to OSC 11 is coming. All four terminals above answered DA1, tmux and Herdr included.

[ADR-004](004-only-the-widget-talks-to-the-terminal.md) has the widget alone talk to the terminal, and the answers so far, about the cursor, come back mixed with the keys while the search runs. An answer read that way has no deadline of its own: keys and a resize keep the search busy, a search can end before the answer comes, and an answer read in part leaves its rest to be taken for keys.

## Decision

- `ui.theme` is either the name of one theme, used whatever the background, with nothing asked, or a pair: a map of `light` and `dark`, both of them, one theme for each kind of background. The default is a pair, so that the search reads on a light terminal without a config.
- What `ui.theme` means follows from its shape alone, and a config that names one theme keeps meaning what it did before pairs.
- With a pair, each search asks the terminal its background, once, when it opens. It is not kept between searches, so a change of the terminal's colors shows at the next `^R`.
- The question is OSC 11 followed by DA1. The widget sends it when the first frame asks for it, before it reads any key, and reads the answers itself, apart from the keys, to a deadline of its own counted from the question ([widget.zsh](../../internal/zsh/widget.zsh)). It passes the answer to OSC 11, or that none came, to `zhist search` in a message of its own. The keys typed meanwhile are kept, and read before the terminal's, as if typed after it: each goes as it would have, and those left when the search ends go back to ZLE. This replaces, for the background, the sentence of ADR-004 that has an answer come back with the keys for `zhist search` to read from them.
- An answer to OSC 11 before the answer to DA1 gives the background; light or dark follows from its brightness. The answer to DA1 coming first, or nothing by the deadline, means the terminal does not say, and the dark theme of the pair is used. Once an answer has begun, the widget reads on to its end, longer than the deadline, so that no part of it is left to be read as keys. An answer that comes after the deadline, during the search or at its end, is dropped, never read as keys, and its rest is waited for as long. The deadline is long enough for a slow link, such as SSH or a terminal drawn in a browser under load: a terminal that answers DA1 ends the wait as soon as it does, so only one that answers neither waits it out. A shell remembers a terminal that answered neither and asks it no more, until an answer to DA1 comes after all. Both times are constants, not settings: they only bound a terminal that answers neither, or answers in part, which is rare.
- The widget asks only when `zhist search` asks in the first frame, and `zhist search` asks only when the widget says it can, so that a widget and a `zhist` of different versions open the search in the dark theme of the pair, without a question.
- The first frame, which asks, is not drawn, so that the search never shows in one theme and then in the other.

Rejected:

- `CSI ? 996 n`, or the system's appearance: both gave the wrong answer in the terminals measured.
- `COLORFGBG`: few terminals set it, and it does not change with the terminal's colors.
- OSC 11 alone, with a timeout: tmux and Herdr would cost the whole timeout at every search.
- A short deadline, without remembering a silent terminal: a slow link answers after it, and is shown the dark theme. A recording in VHS under load did.
- The answers mixed with the keys, as the answer about the cursor is: the reasons in Context.
- Ask once per shell, at init or at the first search, and keep the answer: a change of the terminal's colors would not show until a new shell, and the answer costs about a millisecond.
- `zhist search` asking the terminal itself: against [ADR-004](004-only-the-widget-talks-to-the-terminal.md).
- `ui.theme: auto` for a pair zhist chooses: it reads as the name of a theme.
- A map with only one of `light` and `dark`, the other from the default: it reads like one theme named alone, yet asks the terminal and shows another theme on the other kind of background.
- A name and a flag for following the background (`theme.name`, `theme.auto`): following needs two themes, and the flag allows combinations that mean nothing, a name with the flag on, or neither.
- `ui.theme` always a map of `light`, `dark` and how the background is chosen (`auto`, `light`, `dark`): clear in itself, but every config that names one theme would become an error, and one theme would take two lines.

## Consequences

- Inside tmux without a color from outside, and inside Herdr, a pair always gives its dark theme; users there name a theme alone.
- A search with a pair opens later than one with a theme named alone, by the terminal's round trip. In a terminal that answers neither, the first search of a shell waits the whole deadline.
- When nothing came by the deadline, the end of the search waits for the answer to DA1 as for one about the cursor, for a moment; an answer slower than that reaches ZLE as text.
- The widget's key reading takes an OSC answer and a DA1 answer whole wherever it reads, so that it can drop them.
- An answer that stops partway for longer than the time its rest is waited for, as when a slow link splits it, leaves the rest to be read as keys. Holding that an answer is still open past that time was not done: a rest that never comes would then take the user's keys.
- Another question asked when the search opens joins this one, before the keys, rather than the answers that come mixed with them.

## Not decided here

- Following a change of the terminal's colors while a search is open (mode 2031 notifications).
