# The scopes: ^R shows them for a moment, and again goes to the next while
# they show. In a worktree, dir is the worktree and repo the whole repository.
#
# Run with: mise run demo scopes

Output scopes.mp4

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
Type " cd ../rocket.wt/fix-auth"
Enter
Sleep 500ms
Ctrl+L
Sleep 500ms
Show

Sleep 640ms
# The first ^R opens the search, in global
Type "go test"
Sleep 320ms
Ctrl+R
Sleep 2.4s

# ^R shows them again; left alone, they go away and the scope stays
Ctrl+R
Sleep 2.4s

# ^R shows them, and again goes to dir: what ran in this worktree
Ctrl+R
Sleep 640ms
Ctrl+R
Sleep 1.2s

# Once more while they show, repo: the repository's checkout and worktrees together
Ctrl+R
Sleep 2.8s

Escape
Sleep 1.2s
