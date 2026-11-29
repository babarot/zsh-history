# zhist is called through this function, which passes the body what a child
# process cannot see: $HISTFILE, which zsh does not export, and the
# repository the shell is in. Written with the keyword, an alias named zhist
# does not stop it being defined.
function zhist {
  # For zhist doctor only, what it checks: the history options that matter,
  # SAVEHIST, and the hooks
  local o
  local -a on hooks
  if [[ $1 == doctor ]]; then
    for o in inc_append_history inc_append_history_time share_history extended_history hist_save_by_copy hist_fcntl_lock; do
      [[ -o $o ]] && on+=($o)
    done
    (( ${+precmd_functions[(r)_zhist_precmd]} && ${+zshaddhistory_functions[(r)_zhist_zshaddhistory]} )) && hooks+=(record)
    [[ $(bindkey -M main 2>/dev/null) == *zhist-search* ]] && hooks+=(search)
  fi
  ZHIST_HISTFILE=$HISTFILE ZHIST_REPO=$_zhist_repo \
    ZHIST_SETOPTS=${(j: :)on} ZHIST_HOOKS=${(j: :)hooks} ZHIST_SAVEHIST=${SAVEHIST:-0} \
    command zhist "$@"
}

autoload -Uz add-zsh-hook
add-zsh-hook chpwd _zhist_update_repo
_zhist_update_repo
