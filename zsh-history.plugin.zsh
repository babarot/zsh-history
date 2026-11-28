# For zsh plugin managers: loads what zhist init zsh prints. zhist itself
# comes from your package manager; see the README.
if (( $+commands[zhist] )); then
  eval "$(command zhist init zsh)"
else
  print -u2 "zsh-history: zhist is not in PATH; install it (see https://github.com/babarot/zsh-history)"
fi
