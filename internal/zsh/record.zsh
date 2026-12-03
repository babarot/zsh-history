# The record hook appends where each command was run to records.tsv: its
# hash, the time, $PWD, the repository and its exit status. It records only
# the commands zsh saves to $HISTFILE, so it settles each command one command
# later:
#
# 1. zshaddhistory notes the time, $PWD and the repository of the command,
#    and the text zsh was given. It writes nothing, and never stops zsh from
#    saving.
# 2. The precmd after the command reads its number and its text as zsh saved
#    it ($history after hist_reduce_blanks and the like), and its exit
#    status. zsh gives each precmd hook the command's $?, whatever the hooks
#    before it returned.
# 3. The same precmd settles the command noted before this one: zsh saved it
#    when its number is not the one this command took and $history still has
#    it. A command zsh did not save is gone, or its number taken.
#
# The last command of a shell is never settled.
zmodload zsh/system zsh/datetime

typeset -g _zhist_added=0 _zhist_added_text= _zhist_added_time= _zhist_added_dir= _zhist_added_repo=
typeset -g _zhist_noted= _zhist_noted_text= _zhist_noted_time= _zhist_noted_dir= _zhist_noted_repo= _zhist_noted_status=

_zhist_zshaddhistory() {
  _zhist_added=1
  _zhist_added_text=${1%$'\n'}
  _zhist_added_time=$EPOCHSECONDS
  _zhist_added_dir=$PWD
  _zhist_added_repo=$_zhist_repo
  return 0
}

_zhist_precmd() {
  # First, before any command sets $? again. Not $status, which is zsh's
  # own name for $?
  local -i rc=$?
  (( _zhist_added )) || return 0
  emulate -L zsh
  _zhist_added=0
  local -i n=$(( HISTCMD - 1 ))
  local text=$history[$n]
  # Whether the line zsh saved is the one it was given: with share_history
  # it may be another shell's. They are compared without blanks and
  # backslash-newlines, which hist_reduce_blanks and the parser drop or keep
  # in ways not worth redoing here; telling another command apart is enough
  local saved=${text//\\$'\n'/} given=${_zhist_added_text//\\$'\n'/}
  local -i same=0
  [[ ${saved//[$' \t\n']/} == ${given//[$' \t\n']/} ]] && same=1
  if [[ -n $_zhist_noted ]]; then
    if (( _zhist_noted == n )) && [[ $text == "$_zhist_noted_text" ]]; then
      # No new number. For an empty line, or one hist_verify only expanded,
      # the noted command waits for the next one. The same command again,
      # folded by hist_ignore_dups or saved where a refused one was, is
      # noted again with this run's place
      (( same )) && [[ -n ${given//[$' \t\n']/} ]] || return 0
    elif (( _zhist_noted != n )) && [[ $history[$_zhist_noted] == "$_zhist_noted_text" ]]; then
      _zhist_record "$_zhist_noted_time" "$_zhist_noted_text" "$_zhist_noted_dir" "$_zhist_noted_repo" "$_zhist_noted_status"
    fi
  fi
  _zhist_noted=
  (( same )) || return 0
  # zsh keeps a command HISTORY_IGNORE matches in memory, and leaves it out
  # only of $HISTFILE
  [[ -n $HISTORY_IGNORE && $text == ${~HISTORY_IGNORE} ]] && return 0
  _zhist_noted=$n
  _zhist_noted_text=$text
  _zhist_noted_time=$_zhist_added_time
  _zhist_noted_dir=$_zhist_added_dir
  _zhist_noted_repo=$_zhist_added_repo
  _zhist_noted_status=$rc
  return 0
}

# _zhist_escape sets REPLY to $1 with backslashes, tabs and newlines as \\,
# \t and \n, as records.Escape in Go.
_zhist_escape() {
  REPLY=${1//\\/\\\\}
  REPLY=${REPLY//$'\t'/\\t}
  REPLY=${REPLY//$'\n'/\\n}
}

# _zhist_line sets REPLY to the c line, without its newline, of command $2
# run at $1 in $3, inside the repository $4, that exited with status $5.
_zhist_line() {
  emulate -L zsh
  local line
  _zhist_hash "$2"
  line="c	$1	$REPLY	"
  _zhist_escape "$3"
  line+="$REPLY	"
  _zhist_escape "$4"
  REPLY="$line$REPLY	$5"
}

# _zhist_pending sets REPLY to the c line of the command this shell noted
# and has not settled yet, the one it ran last, or to nothing. The search
# takes it as a record it does not keep, so that the command it ran last
# shows where it was run before the next command settles it. It matches
# only a command $HISTFILE has, so one zsh did not save shows nowhere.
_zhist_pending() {
  REPLY=
  [[ -n $_zhist_noted ]] || return 0
  _zhist_line "$_zhist_noted_time" "$_zhist_noted_text" "$_zhist_noted_dir" "$_zhist_noted_repo" "$_zhist_noted_status"
}

# _zhist_record appends the record of command $2 run at $1 in $3, inside the
# repository $4, that exited with status $5. A shell that cannot take the
# lock in a moment drops the record rather than keep the prompt waiting.
_zhist_record() {
  emulate -L zsh
  local dir=$XDG_DATA_HOME lock fd= REPLY line new=0
  [[ $dir == /* ]] || dir=$HOME/.local/share
  dir+=/zhist
  if [[ ! -d $dir ]]; then
    command mkdir -p -m 700 -- $dir 2>/dev/null || return 0
  fi
  # zsystem flock opens the lock file, but does not make it
  if [[ ! -e $dir/records.lock ]]; then
    sysopen -w -o creat -m 600 -u fd $dir/records.lock 2>/dev/null || return 0
    exec {fd}>&-
  fi
  zsystem flock -r -t 0.2 -f lock $dir/records.lock 2>/dev/null || return 0
  [[ -e $dir/records.tsv ]] || new=1
  if sysopen -w -a -o creat -m 600 -u fd $dir/records.tsv 2>/dev/null; then
    _zhist_line "$@"
    line=$REPLY
    (( new )) && line="v	1"$'\n'$line
    print -r -u $fd -- $line
    exec {fd}>&-
  fi
  zsystem flock -u $lock
  return 0
}

add-zsh-hook zshaddhistory _zhist_zshaddhistory
add-zsh-hook precmd _zhist_precmd
