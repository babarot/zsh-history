# Vim mode: Esc for normal, j and k on the list, and the query edited with
# operators, a text object, undo and visual.
#
# Run with: mise run demo vim

Output vim.mp4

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
Type "/data/.bin/home /tmp/demo /data/.bin/zhist && mkdir -p /tmp/demo/.config/zhist && printf 'controls:\n  vim:\n    enabled: true\n' > /tmp/demo/.config/zhist/config.yaml && exec env HOME=/tmp/demo ZDOTDIR=/tmp/demo COLORTERM=truecolor TERM=xterm-256color LANG=C.UTF-8 LC_ALL=C.UTF-8 zsh -i"
Enter
Sleep 1.5s
Ctrl+L
Sleep 500ms
Show

Sleep 800ms
# It opens in insert, where typing narrows as without vim mode
Ctrl+R
Sleep 1s
Type "git log --oneline"
Sleep 1.5s

# Esc for normal: j and k move the list
Escape
Sleep 1.2s
Type "j"
Sleep 600ms
Type "k"
Sleep 1s

# daW deletes the last word
Type "daW"
Sleep 1.8s
# cw changes log to push
Type "0w"
Sleep 600ms
Type "cw"
Sleep 500ms
Type "push"
Sleep 1s
Escape
Sleep 1.5s
# u takes it back
Type "u"
Sleep 1.5s

# v selects a part of the query, and d deletes it
Type "0v"
Sleep 500ms
Type "e"
Sleep 400ms
Type "e"
Sleep 1.2s
Type "d"
Sleep 1.5s
Type "u"
Sleep 1.2s

# Enter puts the command on the line
Type "jj"
Sleep 1s
Enter
Sleep 2.5s
