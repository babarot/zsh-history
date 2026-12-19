# The search widget. ZLE draws everything: the widget reads the keys, sends
# each read to zhist search --zle as one numbered line, and applies the
# frame zhist answers with the same number to BUFFER, CURSOR, POSTDISPLAY
# and region_highlight. A frame with an older number is skipped, so keys
# typed faster than the frames come never leave the screen behind.
#
# zhist is joined by two named pipes, not a coproc, which the shell has
# only one of and which would close the user's own.
zmodload zsh/system zsh/datetime
zmodload -F zsh/files b:zf_mkdir b:zf_rm b:zf_rmdir

# _zhist_hex sets REPLY to the bytes of $1 in hex.
_zhist_hex() {
  emulate -L zsh
  setopt no_multibyte
  local c h
  REPLY=
  for c in "${(@s::)1}"; do
    [[ -n $c ]] || continue
    printf -v h '%02x' "'$c"
    REPLY+=$h
  done
}

# _zhist_unescape sets REPLY to $1 with \\, \t and \n undone, as
# records.Unescape in Go. A value holds no NUL, which stands for a
# backslash meanwhile.
_zhist_unescape() {
  REPLY=${1//\\\\/$'\0'}
  REPLY=${REPLY//\\t/$'\t'}
  REPLY=${REPLY//\\n/$'\n'}
  REPLY=${REPLY//$'\0'/\\}
}

# _zhist_readline sets REPLY to the next line from fd $1, without its
# newline, by the time EPOCHREALTIME reaches $2. It returns 1 at the end of
# the input or at that time, or when ^C was pressed. read -t would limit
# only the wait for the first byte, so a zhist that stopped mid-line would
# keep the shell waiting; sysread waits for what comes, up to the time.
# _zhist_rbuf holds what came after the last newline; the whole lines
# before it are split once into _zhist_lines, read from _zhist_li on, since
# cutting a line at a time off a long buffer copies it for each line
typeset -g _zhist_rbuf=
typeset -ga _zhist_lines
typeset -gi _zhist_li=1
_zhist_readline() {
  local fd=$1 chunk
  local -F left
  if (( _zhist_li <= $#_zhist_lines )); then
    REPLY=$_zhist_lines[_zhist_li++]
    return 0
  fi
  while [[ $_zhist_rbuf != *$'\n'* ]]; do
    (( left = $2 - EPOCHREALTIME ))
    (( left > 0 && ! interrupted )) || return 1
    sysread -t $(( left < 0.2 ? left : 0.2 )) -i $fd -s 65536 chunk
    case $? in
      (0) _zhist_rbuf+=$chunk ;;
      (4)
        # Nothing came. A zhist that has exited answers no more, so no need
        # to wait it out; the pipe stays open for writing here, so its end
        # never shows. What it wrote before it exited is read first
        if ! kill -0 $pid 2>/dev/null; then
          sysread -t 0 -i $fd -s 65536 chunk && { _zhist_rbuf+=$chunk; continue }
          return 1
        fi
        ;;
      (*) return 1 ;;
    esac
  done
  _zhist_lines=("${(@ps:\n:)${_zhist_rbuf%$'\n'*}}")
  _zhist_rbuf=${_zhist_rbuf##*$'\n'}
  REPLY=$_zhist_lines[1]
  _zhist_li=2
  return 0
}

# _zhist_apply reads frames from fd $2 until the one numbered $1, for at
# most 2 seconds, and applies it. It returns 1 when that frame ends the
# search, setting _zhist_result for one accepted, and 2 when no frame
# comes in time or ^C was pressed.
_zhist_apply() {
  local want=$1 fd=$2 line kind rest REPLY
  local -a rows hl
  local q= c=0 seen=0 end= fm=0 fa=0 ft=0 fk=0 fb=0
  local -F deadline=$(( EPOCHREALTIME + 2 ))
  while _zhist_readline $fd $deadline; do
    line=$REPLY
    kind=${line%%$'\t'*}
    rest=${line#*$'\t'}
    case $kind in
      (s) (( seen = rest == want )); rows=(); hl=(); q= c=0 end= fm=0 fa=0 ft=0 fk=0 fb=0 ;;
      (m) fm=1 ;;
      (k) fk=$rest ;;
      (t) ft=$rest ;;
      (a) fa=1 ;;
      (b) fb=1 ;;
      (q) _zhist_unescape $rest; q=$REPLY ;;
      (c) c=$rest ;;
      # What this system's zsh cannot print it would show as <1f979> and
      # the like, wider than zhist counts; one character for one keeps the
      # h offsets right
      (p) _zhist_unescape $rest; rows+=("${REPLY//[^[:print:]]/?}") ;;
      (h) hl+=("P${rest//$'\t'/ },memo=zhist") ;;
      (r) _zhist_unescape $rest; _zhist_result=$REPLY; end=r ;;
      (x) end=x ;;
      (e)
        (( seen )) || continue
        [[ -n $end ]] && return 1
        BUFFER=$q
        CURSOR=$c
        (( mouse = fm, askpos = askpos || fa, shape = fk, askbg = fb ))
        # What the frame shows changes with time: a tick is sent then,
        # unless a key comes first
        (( tickat = ft ? EPOCHREALTIME + ft / 1000.0 : 0 ))
        POSTDISPLAY=$'\n'${(pj:\n:)rows}
        # fast-syntax-highlighting colors only after a widget it wrapped;
        # run it here so the query is colored while typing. It sets
        # region_highlight anew, so the rows' entries go after it
        (( $+functions[_zsh_highlight] )) && _zsh_highlight
        region_highlight=("${(@)region_highlight:#*memo=zhist}" $hl)
        return 0
        ;;
    esac
  done
  return 2
}

# _zhist_redraw redraws the line and the rows as one picture: the terminal
# shows none of it until the end (synchronized output, which a terminal
# without it ignores), and the cursor is hidden meanwhile. Otherwise the
# cursor shows on each row as ZLE goes through them, since a move rewrites
# two rows, a character at a time for their colors.
_zhist_redraw() {
  # The stderr redirection goes around: put after >$TTY, it would come too
  # late for an error opening the terminal, as after su
  { print -rn -- $'\e[?2026h\e[?25l' >$TTY } 2>/dev/null
  zle -R
  { print -rn -- $'\e[?25h\e[?2026l' >$TTY } 2>/dev/null
  # The mouse goes on with the first frame that asks for it, reported in
  # SGR, and off when the search ends
  if (( mouse != mouseon )); then
    if (( mouse )); then
      { print -rn -- $'\e[?1000h\e[?1006h' >$TTY } 2>/dev/null
    else
      { print -rn -- $'\e[?1006l\e[?1000l' >$TTY } 2>/dev/null
    fi
    (( mouseon = mouse ))
  fi
  # The cursor's shape for vim mode's mode (DECSCUSR), and the terminal's
  # own, 0, again when the frame asks for none or the search ends
  if (( shape != shapeon )); then
    { print -rn -- $'\e['$shape' q' >$TTY } 2>/dev/null
    (( shapeon = shape ))
  fi
  # Where the cursor is, now that ZLE has put it back on the line (CPR,
  # which every terminal answers); the answer comes as keys
  if (( askpos )); then
    { print -rn -- $'\e[6n' >$TTY } 2>/dev/null
    (( askpos = 0, askwait++ ))
  fi
}
# _zhist_getc sets c to the next character typed, waiting up to $1
# seconds: first those that came while the terminal was asked its
# background, kept in _zhist_ahead, then the terminal's. It returns 1 when
# none came.
typeset -g _zhist_ahead=
_zhist_getc() {
  if [[ -n $_zhist_ahead ]]; then
    c=${_zhist_ahead[1]}
    _zhist_ahead=${_zhist_ahead[2,-1]}
    return 0
  fi
  read -t $1 -k c
}

# _zhist_askbg asks the terminal its background, OSC 11 and then DA1, which
# every terminal answers, and in order (ADR-005). It sets REPLY to the
# answer to OSC 11, empty for none. The answers are read apart from the
# keys, to a deadline from the question: long, for a slow link, since the
# answer to DA1 ends the wait at once and only a terminal that answers
# neither waits it out. Once an answer has begun, its rest is waited for a
# while more. What else comes is typed meanwhile, and kept in _zhist_ahead
# for the key loop. It returns 1 when the answer to DA1 did not come, and
# may come later.
# _zhist_bgsilent is set when a terminal answered neither, so that this
# shell does not wait for it again, until an answer to DA1 comes late.
typeset -gi _zhist_bgsilent=0
_zhist_askbg() {
  local c s ans=
  local -F start=$EPOCHREALTIME until left
  (( until = start + 1 ))
  REPLY=
  { print -rn -- $'\e]11;?\a\e[c' >$TTY } 2>/dev/null || return 1
  while (( (left = until - EPOCHREALTIME) > 0 )) && read -t $left -k c; do
    if [[ $c != $'\e' ]]; then
      _zhist_ahead+=$c
      continue
    fi
    s=$c
    read -t 0.05 -k c && s+=$c
    case $c in
      (']')
        # An answer has begun: its end, and the answer to DA1, are sure to
        # come, and none of it may be left to be read as keys
        (( until = until > EPOCHREALTIME + 0.5 ? until : EPOCHREALTIME + 0.5 ))
        while (( (left = until - EPOCHREALTIME) > 0 )) && read -t $left -k c; do
          s+=$c
          [[ $s == *($'\a'|$'\e\\') ]] && break
        done
        ans=$s
        ;;
      ('[')
        while read -t 0.05 -k c; do
          s+=$c
          [[ $c == [@-~] ]] && break
        done
        if [[ $s == $'\e[?'*c ]]; then
          REPLY=$ans
          return 0
        fi
        _zhist_ahead+=$s
        ;;
      (*) _zhist_ahead+=$s ;;
    esac
  done
  REPLY=$ans
  return 1
}

_zhist_search() {
  emulate -L zsh
  setopt localtraps no_monitor no_notify
  local orig=$BUFFER dir key c ptail= REPLY
  local -i origcursor=$CURSOR
  local -i in=-1 out=-1 pid=0 n=0 interrupted=0 rc=0 pasting=0 cols=0 lines=0
  local -i mouse=0 mouseon=0 askpos=0 askwait=0 shape=0 shapeon=0 askbg=0
  local -F tickat=0
  typeset -g _zhist_result= _zhist_rbuf= _zhist_ahead=
  _zhist_lines=() _zhist_li=1
  if (( ! $+commands[zhist] )); then
    zle -M "zhist: not found in PATH"
    return 1
  fi
  # The pipes of a shell that died during a search stay behind; the next
  # search takes them away, only one's own and only of a shell that is gone
  local stale
  for stale in ${TMPDIR:-/tmp}/zhist.<->.<->(N/U); do
    stale=${stale:t}
    kill -0 ${${stale#zhist.}%%.*} 2>/dev/null || zf_rm -rf -- ${TMPDIR:-/tmp}/$stale 2>/dev/null
  done
  dir=${TMPDIR:-/tmp}/zhist.$$.${EPOCHREALTIME/./}
  if ! zf_mkdir -m 700 -- $dir 2>/dev/null || ! command mkfifo -m 600 -- $dir/in $dir/out 2>/dev/null; then
    zle -M "zhist: cannot make the pipes in ${dir:h}"
    zf_rm -rf -- $dir 2>/dev/null
    return 1
  fi
  # Both ends open for reading and writing, so that opening returns even
  # when zhist fails to start; a dead zhist then shows as no frame in time
  exec {in}<>$dir/in {out}<>$dir/out
  # ^C comes as a key: the terminal's signal keys are off while the search
  # is open, so that ^C reaches zhist as \x03, which cancels, in the order
  # it was typed. As SIGINT it set a flag the loop below looks at between
  # reads, and when the shell was slow and ^C and what was typed next were
  # both waiting, the loop read the next key before it saw the flag, and
  # that key was lost. The
  # terminal's settings come back at the end; a shell killed meanwhile
  # leaves them, for the shell that started it, or the terminal, to set
  # anew. The trap stays for a SIGINT sent
  # from elsewhere: without one it aborts the widget before the cleanup
  # below and leaves the rows behind
  local tty=
  tty=$(command stty -g <$TTY 2>/dev/null) && command stty -isig <$TTY 2>/dev/null
  trap 'interrupted=1' INT
  # The command this shell ran last, which the record hook settles only
  # after the next one; none without the hook
  REPLY=
  (( $+functions[_zhist_pending] )) && _zhist_pending
  # The pipes' fds are closed for zhist, which would otherwise be a writer
  # of its own input and never see it end
  # ZHIST_ASKS says what this widget can ask the terminal for zhist
  ZHIST_HISTFILE=$HISTFILE ZHIST_REPO=$_zhist_repo ZHIST_PENDING=$REPLY ZHIST_ASKS=background \
    command zhist search --zle --query "$BUFFER" --columns "$COLUMNS" --lines "$LINES" --until "$_zhist_until" \
    <$dir/in >$dir/out 2>$dir/err {in}>&- {out}>&- &!
  pid=$!
  _zhist_apply 0 $out
  rc=$?
  # The first frame asks the terminal's background, for the theme: it is
  # not drawn, and the one for the answer is
  if (( rc == 0 && askbg )); then
    if (( _zhist_bgsilent )); then
      REPLY=
    elif ! _zhist_askbg; then
      (( askwait++ ))
      [[ -z $REPLY ]] && _zhist_bgsilent=1
    fi
    _zhist_hex $REPLY
    if print -r -u $in -- "$(( ++n )) bg $REPLY" 2>/dev/null; then
      _zhist_apply $n $out
      rc=$?
    else
      rc=2
    fi
  fi
  if (( rc == 0 )); then
    _zhist_redraw
    cols=$COLUMNS lines=$LINES
    while :; do
      # zsh keeps COLUMNS and LINES up to date when the terminal changes
      # size, also here; zhist is told, and draws for the new size
      if (( COLUMNS != cols || LINES != lines )); then
        (( cols = COLUMNS, lines = LINES ))
        print -r -u $in -- "$(( ++n )) size $cols $lines" 2>/dev/null || break
        _zhist_apply $n $out
        rc=$?
        (( rc )) && break
        _zhist_redraw
        # On a resize ZLE sets the terminal anew from its own settings, and
        # the signal keys come back on
        [[ -n $tty ]] && command stty -isig <$TTY 2>/dev/null
      fi
      # read waits through a trapped SIGINT, so wait in short slices and
      # look at the flag between them
      if ! _zhist_getc 0.1; then
        (( interrupted )) && break
        if (( tickat && EPOCHREALTIME >= tickat )); then
          (( tickat = 0 ))
          print -r -u $in -- "$(( ++n )) tick" 2>/dev/null || break
          _zhist_apply $n $out
          rc=$?
          (( rc )) && break
          _zhist_redraw
        fi
        continue
      fi
      key=$c
      # The rest of an escape sequence, which may come a moment later. Only
      # that: a key typed after Enter belongs to ZLE, not to the search
      if [[ $key == $'\e' ]] && _zhist_getc 0.01; then
        key+=$c
        case $c in
          ('[')
            # CSI: parameters up to a final byte, 0x40 to 0x7e
            while _zhist_getc 0.05; do
              key+=$c
              [[ $c == [@-~] ]] && break
            done
            ;;
          (O) _zhist_getc 0.05 && key+=$c ;;
          (']')
            # OSC, the terminal's answer about its background that came
            # after the deadline: up to BEL or ST, waiting for its rest as
            # long as the first read does
            local -F oscend=$(( EPOCHREALTIME + 0.5 ))
            while (( EPOCHREALTIME < oscend )) && _zhist_getc $(( oscend - EPOCHREALTIME )); do
              key+=$c
              [[ $key == *($'\a'|$'\e\\') ]] && break
            done
            ;;
        esac
      fi
      # Answers to the question about the background that came late are
      # dropped
      if [[ $key == $'\e]'* || $key == $'\e[?'*c ]]; then
        if [[ $key == *c ]]; then
          (( askwait > 0 && askwait-- ))
          _zhist_bgsilent=0
        fi
        continue
      fi
      # A bracketed paste goes in messages of what has come, up to 1024
      # characters each; the query is one line, so more is read and
      # dropped, and a message always fits in the pipe. Its end is never
      # made up: zhist stays in the paste until the real end arrives, so a
      # newline coming late is still pasted text, never Enter
      # The end may be split between two messages, so the last characters
      # of the one before count too
      [[ $key == $'\e[200~' ]] && pasting=1 ptail=
      if (( pasting )); then
        while [[ $ptail$key != *$'\e[201~' ]] && _zhist_getc 0.05; do
          key+=$c
          (( $#key > 1024 + 12 )) && key=${key[1,1024]}${key[-6,-1]}
        done
        if [[ $ptail$key == *$'\e[201~' ]]; then
          pasting=0 ptail=
        else
          ptail+=$key
          ptail=${ptail[-5,-1]}
        fi
      fi
      [[ $key == $'\e['<->';'<->R ]] && (( askwait > 0 && askwait-- ))
      _zhist_hex $key
      print -r -u $in -- "$(( ++n )) $REPLY" 2>/dev/null || break
      _zhist_apply $n $out
      rc=$?
      (( rc )) && break
      (( interrupted )) && break
      _zhist_redraw
    done
  fi
  local msg=
  if (( rc == 2 && ! interrupted )); then
    # What zhist said before it stopped, else that it did not answer
    msg=$(<$dir/err) 2>/dev/null
    msg=${${msg%%$'\n'*}:-"zhist: the search did not answer"}
  fi
  (( interrupted || rc == 2 )) && _zhist_result=
  [[ -n $tty ]] && command stty $tty <$TTY 2>/dev/null
  # Closing the pipe ends zhist; kill it too, in case it hangs
  exec {in}>&- {out}>&-
  kill $pid 2>/dev/null
  zf_rm -rf -- $dir 2>/dev/null
  # The mouse goes off first, so that no report comes after what is read
  # here
  if (( mouseon )); then
    { print -rn -- $'\e[?1006l\e[?1000l' >$TTY } 2>/dev/null
    (( mouseon = 0 ))
  fi
  # An answer about the cursor still on its way, and mouse reports sent
  # before the mouse went off, would reach ZLE as keys: what comes for a
  # moment is read, those are dropped, and the rest is given back to ZLE as
  # it came. Without an answer due, only what is there already is read
  local back=$_zhist_ahead
  _zhist_ahead=
  local -F wait=0 until
  (( askwait )) && wait=0.1
  (( until = EPOCHREALTIME + wait ))
  while read -t $(( until > EPOCHREALTIME ? until - EPOCHREALTIME : 0 )) -k c; do
    if [[ $c == $'\e' ]]; then
      # An OSC's rest is waited for as long as the first read does
      while read -t $([[ $c == $'\e]'* ]] && print 0.5 || print 0.05) -k key; do
        c+=$key
        if [[ $c == $'\e]'* ]]; then
          [[ $c == *($'\a'|$'\e\\') ]] && break
        elif [[ $key == [@-~] && $c != $'\e[' && $c != $'\e]' ]]; then
          break
        fi
      done
    fi
    [[ $c == $'\e[?'*c ]] && _zhist_bgsilent=0
    if [[ $c == $'\e['<->';'<->R || $c == $'\e[?'*c ]]; then
      # Once all are in, nothing more is waited for
      (( askwait > 0 && askwait-- ))
      (( askwait == 0 && (until = 0) ))
      continue
    fi
    [[ $c == $'\e[<'*[Mm] || $c == $'\e]'* ]] && continue
    back+=$c
  done
  [[ -n $back ]] && zle -U -- "$back"
  (( mouse = 0, askpos = 0, shape = 0 ))
  POSTDISPLAY=
  region_highlight=("${(@)region_highlight:#*memo=zhist}")
  if (( rc == 1 )) && [[ -n $_zhist_result ]]; then
    BUFFER=$_zhist_result
    CURSOR=$#BUFFER
  else
    BUFFER=$orig
    CURSOR=$origcursor
  fi
  (( $+functions[_zsh_highlight] )) && _zsh_highlight
  _zhist_redraw
  # After the rows are gone, so that no list looks alive beside the message
  [[ -n $msg ]] && zle -M $msg
  return 0
}
zle -N zhist-search _zhist_search

# _zhist_until is when this shell last took in $HISTFILE. The search shows
# the history as of then, as $history has it, so that what other shells ran
# since does not come first until this shell runs a command. With
# share_history zsh takes in what other shells saved each time a command
# line, empty or not, is done with: after the command, before the prompt.
# HISTCMD moves on when it took in or saved a line. The shell's own last
# command started before this time, so it stays. What another shell started
# in the same second, or started before and saved after the command ended,
# still shows. 0, before the first prompt, leaves out nothing.
typeset -gi _zhist_until=0 _zhist_until_histcmd=-1
_zhist_note_until() {
  (( HISTCMD == _zhist_until_histcmd )) && return 0
  _zhist_until_histcmd=$HISTCMD
  _zhist_until=$EPOCHSECONDS
}
autoload -Uz add-zsh-hook
add-zsh-hook precmd _zhist_note_until
