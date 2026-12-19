# Vim mode, in an infrastructure repository: Esc for normal, j and k on the
# list, A to type on, ciw on a flag, f to a word, viw and c to change it,
# undo, daW, and a count on j.
#
# Run with: mise run demo vim

Output vim.mp4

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
Type "/data/.bin/home /tmp/demo /data/.bin/zhist && mkdir -p /tmp/demo/.config/zhist && printf 'controls:\n  vim:\n    enabled: true\n' > /tmp/demo/.config/zhist/config.yaml && exec env HOME=/tmp/demo ZDOTDIR=/tmp/demo COLORTERM=truecolor TERM=xterm-256color LANG=C.UTF-8 LC_ALL=C.UTF-8 zsh -i"
Enter
Sleep 1.5s
Type " cd ../infra"
Enter
Sleep 500ms
Ctrl+L
Sleep 500ms
Show

Sleep 640ms
# It opens in insert, where typing narrows as without vim mode
Ctrl+R
Sleep 800ms
Type "terraform plan"
Sleep 1.2s

# Esc for normal: j and k move the list
Escape
Sleep 800ms
Type "j"
Sleep 320ms
Type "j"
Sleep 320ms
Type "j"
Sleep 320ms
Type "j"
Sleep 480ms
Type "k"
Sleep 800ms

# A goes back to insert at the end, where a part of a flag narrows on
Type "A"
Sleep 480ms
Type " -tar"
Sleep 1.2s
Escape
Sleep 800ms

# ciw changes the flag's word: -tar becomes -var-file
Type "ciw"
Sleep 640ms
Type "var-file"
Sleep 480ms
Escape
Sleep 1.2s

# f jumps to plan, viw selects just that word, and c changes it to apply
Type "0fp"
Sleep 640ms
Type "viw"
Sleep 960ms
Type "c"
Sleep 400ms
Type "apply"
Sleep 480ms
Escape
Sleep 1.44s

# u takes it back
Type "u"
Sleep 1.2s

# daW at the end deletes the flag, and the list widens to every plan
Type "$"
Sleep 400ms
Type "daW"
Sleep 1.2s

# A count: 2j goes two down, and Enter puts the command on the line
Type "2j"
Sleep 960ms
Enter
Sleep 2s
