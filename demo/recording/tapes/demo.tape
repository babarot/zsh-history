# The demo in the README: narrow the history by words, look through it,
# change the scope to the repository, and put a command on the line.
#
# Run with: mise run demo
# zsh runs zhist for real, in a made-up home (demo/recording) with three
# weeks of history and the records zhist would have made.

Output demo.mp4

# Tokyo Night, zhist's default theme
Set Theme { "name": "tokyonight", "black": "#15161e", "red": "#f7768e", "green": "#9ece6a", "yellow": "#e0af68", "blue": "#7aa2f7", "magenta": "#bb9af7", "cyan": "#7dcfff", "white": "#a9b1d6", "brightBlack": "#414868", "brightRed": "#f7768e", "brightGreen": "#9ece6a", "brightYellow": "#e0af68", "brightBlue": "#7aa2f7", "brightMagenta": "#bb9af7", "brightCyan": "#7dcfff", "brightWhite": "#c0caf5", "background": "#1a1b26", "foreground": "#c0caf5", "selection": "#283457", "cursor": "#c0caf5" }

Set Shell "bash"
Set FontFamily "JetBrains Mono"
Set FontSize 16
Set Width 1400
Set Height 600
Set Padding 20
Set TypingSpeed 80ms
Set Framerate 30

Hide
Type "/data/.bin/home /tmp/demo /data/.bin/zhist && exec env HOME=/tmp/demo ZDOTDIR=/tmp/demo COLORTERM=truecolor TERM=xterm-256color LANG=C.UTF-8 LC_ALL=C.UTF-8 zsh -i"
Enter
Sleep 1.5s
Ctrl+L
Sleep 500ms
Show

Sleep 800ms
# Words narrow the history, newest first, with when and where each ran
Type "git"
Sleep 400ms
Ctrl+R
Sleep 2.5s
Down
Sleep 700ms
Down
Sleep 700ms
Down
Sleep 1.2s

# Another word: commands holding both
Type " log"
Sleep 2s
Backspace 4
Sleep 1s

# ^R again shows the scopes; while they show, it goes to the next
Ctrl+R
Sleep 1.2s
Ctrl+R
Sleep 1.5s
Ctrl+R
Sleep 2.5s
# repo holds what ran in the repository's worktrees too
Down@250ms 5
Sleep 1.5s

# Enter puts the command on the line, without running it
Enter
Sleep 2.5s
