# _zhist_repo names the git repository $PWD is in, as the records do:
# origin's URL as host/owner/name, path:<toplevel> for a repository without
# origin, or empty outside one. It reads .git and the config itself and runs
# no git, since it runs on every cd. It looks again on every cd, so that a
# repository given an origin later is named by it from the next cd. Like
# git, it looks from the physical directory, so that a directory reached
# through a symlink into a repository is in it.
typeset -g _zhist_repo=

_zhist_update_repo() {
  emulate -L zsh
  local dir=${PWD:A} top= REPLY
  while :; do
    if [[ -e $dir/.git ]]; then
      top=$dir
      break
    fi
    [[ $dir == / || -z $dir ]] && break
    dir=${dir:h}
  done
  if [[ -z $top ]]; then
    _zhist_repo=
    return
  fi
  _zhist_repo_of $top
  _zhist_repo=$REPLY
}

# _zhist_repo_of sets REPLY to the name of the repository whose toplevel is
# $1.
_zhist_repo_of() {
  emulate -L zsh
  setopt extended_glob
  local top=$1 gitdir=$1/.git common line
  REPLY=
  if [[ -f $gitdir ]]; then
    # A worktree or a submodule: .git says where its git directory is
    line=$(<$gitdir)
    if [[ $line != gitdir:* ]]; then
      REPLY=path:$top
      return
    fi
    gitdir=${${line#gitdir:}##[[:space:]]#}
    [[ $gitdir == /* ]] || gitdir=$top/$gitdir
  fi
  common=$gitdir
  # A worktree shares the config of the repository it was added from
  if [[ -f $gitdir/commondir ]]; then
    common=$(<$gitdir/commondir)
    [[ $common == /* ]] || common=$gitdir/$common
  fi
  [[ -r $common/config ]] && _zhist_origin_url $common/config
  if [[ -z $REPLY ]]; then
    REPLY=path:$top
    return
  fi
  _zhist_normalize_url $REPLY
}

# _zhist_origin_url sets REPLY to the first url of [remote "origin"] in the
# git config $1, or to nothing. As git, it takes a key after the section on
# the same line, and a value continued with a backslash at the end of a line.
_zhist_origin_url() {
  emulate -L zsh
  setopt extended_glob
  local line next in=0
  REPLY=
  while IFS= read -r line || [[ -n $line ]]; do
    line=${line##[[:space:]]#}
    if [[ $line == \[* ]]; then
      # [remote "origin"]: the section in any case, the name exactly
      if [[ ${line%%\]*} == (#i)\[remote(#I)[[:space:]]##\"origin\" ]]; then
        in=1
      else
        in=0
      fi
      [[ $line == *\]* ]] || continue
      line=${${line#*\]}##[[:space:]]#}
    fi
    (( in )) && [[ $line == (#i)url[[:space:]]#=* ]] || continue
    # An odd number of backslashes at the end continues the value
    while [[ $line == (|*[^\\])(\\\\)#\\ ]] && IFS= read -r next; do
      line=${line%\\}$next
    done
    _zhist_config_value ${line#*=}
    return
  done <$1
}

# _zhist_config_value sets REPLY to the value of a git config line, given
# what follows its =, as git reads it: quotes kept together, a backslash
# escaping the next character, and # or ; outside quotes starting a comment.
# Blanks around it are dropped, those inside quotes kept.
_zhist_config_value() {
  emulate -L zsh
  local s=$1 c quoted=0 kept=0
  local -i i
  REPLY=
  for (( i = 1; i <= $#s; i++ )); do
    c=$s[i]
    if [[ $c == \\ ]]; then
      (( i++ ))
      case $s[i] in
        (n) REPLY+=$'\n' ;;
        (t) REPLY+=$'\t' ;;
        (b) REPLY=${REPLY%?} ;;
        (*) REPLY+=$s[i] ;;
      esac
      kept=$#REPLY
    elif [[ $c == \" ]]; then
      (( quoted = !quoted ))
    elif (( ! quoted )) && [[ $c == [\#\;] ]]; then
      break
    elif (( ! quoted )) && [[ $c == [[:space:]] ]]; then
      # Kept only when something follows
      [[ -n $REPLY ]] && REPLY+=$c
    else
      REPLY+=$c
      kept=$#REPLY
    fi
  done
  REPLY=$REPLY[1,kept]
}

# _zhist_normalize_url sets REPLY to the remote URL $1 as host/path, so that
# the forms of one repository are one name: git@github.com:a/b.git,
# https://github.com/a/b and ssh://git@github.com:22/a/b.git are all
# github.com/a/b. A URL with no host, a local path, is path:<url>.
_zhist_normalize_url() {
  emulate -L zsh
  setopt extended_glob
  local url=$1 host= rest=
  if [[ $url == [[:alpha:]][[:alnum:]+.-]#://* ]]; then
    url=${url#*://}
    host=${url%%/*}
    [[ $host != $url ]] && rest=${url#*/}
    host=${host##*@}
    host=${host%:[0-9]#}
  elif [[ $url == [^/:]##:* ]]; then
    # scp-like: [user@]host:path
    host=${${url%%:*}##*@}
    rest=${url#*:}
  fi
  if [[ -z $host ]]; then
    REPLY=path:$1
    return
  fi
  rest=${${rest##/##}%%/##}
  REPLY=${host:l}/${rest%.git}
}
