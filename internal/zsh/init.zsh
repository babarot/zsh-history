# zhist is called through this function, which passes the body what a child
# process cannot see: $HISTFILE, which zsh does not export, and the
# repository the shell is in. Written with the keyword, an alias named zhist
# does not stop it being defined.
function zhist {
  ZHIST_HISTFILE=$HISTFILE ZHIST_REPO=$_zhist_repo command zhist "$@"
}

autoload -Uz add-zsh-hook
add-zsh-hook chpwd _zhist_update_repo
_zhist_update_repo
