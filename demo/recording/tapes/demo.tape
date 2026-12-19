# The demo in the README: narrow the history by words, look through it,
# change the scope to the repository, and put a command on the line. It
# runs in a frontend repository, where pnpm narrows to its scripts.
#
# Run with: mise run demo
# zsh runs zhist for real, in a made-up home (demo/recording) with six
# weeks of history and the records zhist would have made.

Output demo.mp4

# Tokyo Night; vhs.sh records it on Tokyo Night Day too, as NAME-light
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
Type " cd ../web"
Enter
Sleep 500ms
Ctrl+L
Sleep 500ms
Show

Sleep 640ms
# Words narrow the history, newest first, with when and where each ran
Type "pnpm"
Sleep 320ms
Ctrl+R
Sleep 2s
Down
Sleep 560ms
Down
Sleep 560ms
Down
Sleep 960ms

# Another word: commands holding both
Type " test"
Sleep 1.6s
Backspace 5
Sleep 800ms

# ^R again shows the scopes; while they show, it goes to the next
Ctrl+R
Sleep 960ms
Ctrl+R
Sleep 1.2s
Ctrl+R
Sleep 2s
# repo holds what ran in the repository's worktrees too
Down@200ms 5
Sleep 1.2s

# Enter puts the command on the line, without running it
Enter
Sleep 2s
