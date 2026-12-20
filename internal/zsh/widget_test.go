package zsh

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	built     string
	buildErr  error
)

// zhistBinary builds zhist once for the tests, into a directory to put on
// PATH.
func zhistBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "zhist-bin-")
		if err != nil {
			buildErr = err
			return
		}
		out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "zhist"), "../../cmd/zhist").CombinedOutput()
		if err != nil {
			buildErr = err
			t.Logf("go build: %s", out)
		}
		built = dir
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return built
}

// PATH is the system's, so that a zhist installed on the machine is never
// the one run, nor found when the test wants none
const widgetZshrc = `PATH=$BIN:/usr/bin:/bin:/usr/sbin:/sbin
HISTFILE=$EXP/hist; SAVEHIST=1000; HISTSIZE=1000
setopt extended_history share_history hist_ignore_space hist_reduce_blanks
setopt prompt_subst
typeset -i _prompts=0
_count() { (( _prompts++ )) }
precmd_functions=(_count)
PS1='<A $_prompts> '
print $$ >$EXP/pid
unset zle_bracketed_paste
source $EXP/init.zsh
# The pty answers no question: unless a test is about the background, the
# shell takes it for a terminal that does not say, as after its first
# search, so that each search does not wait out the deadline
[[ -n $ZHIST_TEST_ASKBG ]] || _zhist_bgsilent=1
`

// The driver types each step and waits for what it says to appear, escape
// sequences aside, or with them for "raw <text>", or for "sleep <seconds>",
// or for "ended", the end of a search, or kills the shell for "kill".
const widgetDrive = `zmodload zsh/zpty zsh/datetime
setopt extended_glob
E=$1; BIN=$2; shift 2
waitfor() {
  local buf= chunk
  local -F t0=$EPOCHREALTIME
  while (( EPOCHREALTIME - t0 < 10 )); do
    if zpty -r -t A chunk; then
      buf+=$chunk
      if [[ -n $2 ]]; then
        [[ $buf == *"$1"* ]] && return 0
      else
        [[ ${buf//$'\e'[\[\]][0-9;?]#[a-zA-Z@]/} == *"$1"* ]] && return 0
      fi
    else
      sleep 0.02
    fi
  done
  print -ru2 -- "no ${(q)1}; it said ${(q)buf}"
  return 1
}
# The config is the home's too: a runner may set XDG_CONFIG_HOME
zpty -b A env EXP=$E BIN=$BIN ZDOTDIR=$E XDG_DATA_HOME=$E/data XDG_CONFIG_HOME=$E/.config ZHIST_CONFIG= HOME=$E TERM=xterm-256color zsh -d -i
waitfor "<A 1> " || exit 1
while (( $# )); do
  zpty -n -w A "$1"
  if [[ $2 == "sleep "* ]]; then
    # Reading on meanwhile: a shell whose output is not read stops drawing,
    # and then reading keys
    local -F until=$(( EPOCHREALTIME + ${2#sleep } ))
    while (( EPOCHREALTIME < until )); do
      zpty -r -t A chunk || sleep 0.02
    done
  elif [[ $2 == "raw "* ]]; then
    waitfor "${2#raw }" raw || exit 1
  elif [[ $2 == "ended" ]]; then
    # The widget turns the mouse off once the terminal's settings are back,
    # as the search ends
    waitfor $'\e[?1006l' raw || exit 1
  elif [[ $2 == "kill" ]]; then
    # The shell, from outside
    kill -9 $(<$E/pid)
    zpty -d A
    exit 0
  else
    waitfor "$2" || exit 1
  fi
  shift 2
done
zpty -w A exit
while zpty -r A chunk; do :; done
`

type keys struct{ send, until string }

// typeKeys types into an interactive shell with the init code and a
// HISTFILE holding history, and returns what the commands run left in
// $EXP/ran.
func typeKeys(t *testing.T, bin string, history []string, steps []keys) string {
	t.Helper()
	return typeKeysWith(t, bin, "", history, steps)
}

// typeKeysWith is typeKeys with config as zhist's config file, when it is
// not empty.
func typeKeysWith(t *testing.T, bin, config string, history []string, steps []keys) string {
	t.Helper()
	return typeKeysEnv(t, bin, config, nil, history, steps)
}

// typeKeysEnv is typeKeysWith with env added to the shell's environment.
func typeKeysEnv(t *testing.T, bin, config string, env []string, history []string, steps []keys) string {
	t.Helper()
	zsh := zshPath(t)
	home := tempHome(t)
	if config != "" {
		if err := os.MkdirAll(filepath.Join(home, ".config", "zhist"), 0o700); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(home, ".config", "zhist", "config.yaml"), config)
	}
	write(t, filepath.Join(home, ".zshrc"), widgetZshrc)
	write(t, filepath.Join(home, "init.zsh"), Init(Options{}))
	var hist strings.Builder
	for _, h := range history {
		hist.WriteString(": 1:0;" + strings.ReplaceAll(h, "\n", "\\\n") + "\n")
	}
	write(t, filepath.Join(home, "hist"), hist.String())
	args := []string{"-f", "-c", widgetDrive, "zsh", home, bin}
	for _, s := range steps {
		args = append(args, s.send, s.until)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, zsh, args...)
	cmd.Dir = home
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("zsh: %v: %s", err, out)
	}
	// What ran; nothing when nothing did
	ran, _ := os.ReadFile(filepath.Join(home, "ran"))
	return string(ran)
}

// Each command, when run, leaves its name in $EXP/ran
var widgetHistory = []string{
	"print got-41 >>$EXP/ran",
	"print got-42 >>$EXP/ran",
	"print other-42 >>$EXP/ran",
	"print 日本語-2 >>$EXP/ran",
}

func TestWidget(t *testing.T) {
	bin := zhistBinary(t)
	for _, tt := range []struct {
		name  string
		steps []keys
		want  string
	}{
		// The newest first
		{"accept the first", []keys{{"\x12", "scope: global"}, {"\r\r", "<A 2> "}}, "日本語-2\n"},
		{"narrow and accept", []keys{{"\x12", "scope: global"}, {"other\r\r", "<A 2> "}}, "other-42\n"},
		{"move down", []keys{{"\x12", "scope: global"}, {"got\x1b[B\r\r", "<A 2> "}}, "got-41\n"},
		{"ctrl+n and ctrl+p", []keys{{"\x12", "scope: global"}, {"\x0e\x0e\x10\r\r", "<A 2> "}}, "other-42\n"},
		// Typed before the first frame, all in one write
		{"typed at once", []keys{{"\x12got 41\r\r", "<A 2> "}}, "got-41\n"},
		{"starts from the line", []keys{{"print oth", "oth"}, {"\x12", "scope: global"}, {"\r\r", "<A 2> "}}, "other-42\n"},
		{"escape gives the line back", []keys{{"print kept-3 >>$EXP/ran", "kept"}, {"\x12", "scope: global"}, {"got\x1b", "ended"}, {"\r", "<A 2> "}}, "kept-3\n"},
		{"ctrl+c gives the line back", []keys{{"print kept-4 >>$EXP/ran", "kept"}, {"\x12", "scope: global"}, {"\x03", "ended"}, {"\r", "<A 2> "}}, "kept-4\n"},
		// Keys after Enter are ZLE's: they edit the accepted line
		{"typed after accept", []keys{{"\x12", "scope: global"}, {"\r; print tail >>$EXP/ran\r", "<A 2> "}}, "日本語-2\ntail\n"},
		{"paste", []keys{{"\x12", "scope: global"}, {"\x1b[200~oth\x1b[201~\r\r", "<A 2> "}}, "other-42\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if ran := typeKeys(t, bin, widgetHistory, tt.steps); ran != tt.want {
				t.Errorf("ran %q, want %q", ran, tt.want)
			}
		})
	}
}

// TestWidgetUntil checks that the search shows the history as of when the
// shell last took in $HISTFILE: a command another shell saves later comes
// only after this shell has run a command line, here an empty one. The
// other shell is a job that appends to $HISTFILE a second later, as zsh
// does, with the time it started.
func TestWidgetUntil(t *testing.T) {
	// The other shell saves two seconds on: times are in seconds, so one
	// second on would fall in the second of the prompt after mine-1 when
	// the first prompt came late in its second
	ran := typeKeys(t, zhistBinary(t), widgetHistory, []keys{
		{`(sleep 2; print -r -- ": $EPOCHSECONDS:0;print other-9 >>\$EXP/ran" >>$EXP/hist) &!` + "\r", "<A 2> "},
		{"print mine-1 >>$EXP/ran\r", "<A 3> "},
		{"", "sleep 3.5"},
		// Saved since the last prompt: not there yet
		{"\x12", "6 of 6"},
		{"\x1b", "ended"},
		{"\r", "<A 4> "},
		// Taken in by the empty line: there, and the newest
		{"\x12", "7 of 7"},
		{"\r\r", "<A 5> "},
	})
	if want := "mine-1\nother-9\n"; ran != want {
		t.Errorf("ran %q, want %q", ran, want)
	}
}

// TestWidgetPending checks that the command the shell ran last comes first
// in dir, before the hook has settled it: b-2 has no record yet, a-1 has.
func TestWidgetPending(t *testing.T) {
	ran := typeKeys(t, zhistBinary(t), widgetHistory, []keys{
		{"print a-1 >>$EXP/ran\r", "<A 2> "},
		{"print b-2 >>$EXP/ran\r", "<A 3> "},
		{"\x12", "scope: global"},
		{"\x12\x12", "scope: dir"},
		{"\r\r", "<A 4> "},
	})
	if want := "a-1\nb-2\nb-2\n"; ran != want {
		t.Errorf("ran %q, want %q", ran, want)
	}
}

// TestWidgetInterrupt checks ^C, which comes as a key while the search is
// open: the search ends, the line comes back, and no rows are left.
func TestWidgetInterrupt(t *testing.T) {
	bin := zhistBinary(t)
	screen := typeKeys(t, bin, widgetHistory, []keys{
		{"print kept-5 >>$EXP/ran", "kept"},
		{"\x12", "scope: global"},
		{"got", "got"},
		{"\x03", "ended"},
		{"\r", "<A 2> "},
	})
	if !strings.Contains(screen, "kept-5\n") {
		t.Errorf("the line did not come back:\n%s", screen)
	}
}

// TestWidgetNoAnswer runs a zhist that never answers: the widget gives up
// in a moment and gives the line back.
func TestWidgetNoAnswer(t *testing.T) {
	bin := t.TempDir()
	write(t, filepath.Join(bin, "zhist"), "#!/bin/sh\nexec sleep 30\n")
	if err := os.Chmod(filepath.Join(bin, "zhist"), 0o755); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	screen := typeKeys(t, bin, widgetHistory, []keys{
		{"print kept-6 >>$EXP/ran", "kept"},
		{"\x12", "did not answer"},
		{"\r", "<A 2> "},
	})
	if !strings.Contains(screen, "kept-6\n") {
		t.Errorf("the line did not come back:\n%s", screen)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestWidgetNoZhist(t *testing.T) {
	screen := typeKeys(t, t.TempDir(), widgetHistory, []keys{
		{"print kept-7 >>$EXP/ran", "kept"},
		{"\x12", "not found"},
		{"\r", "<A 2> "},
	})
	if !strings.Contains(screen, "kept-7\n") {
		t.Errorf("the line did not come back:\n%s", screen)
	}
}

func TestBind(t *testing.T) {
	for _, tt := range []struct {
		o    Options
		want string
	}{
		{Options{}, `"^R" zhist-search`},
		{Options{Key: "^X'r"}, `"^X'r" zhist-search`},
		{Options{NoBind: true}, `"^R" history-incremental-search-backward`},
	} {
		script := Init(tt.o) + "\nbindkey -M emacs " + quote(cmpKey(tt.o)) + "; bindkey -M viins " + quote(cmpKey(tt.o))
		out, err := exec.Command(zshPath(t), "-f", "-i", "-c", script).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if got := string(out); !strings.HasPrefix(got, tt.want+"\n") {
			t.Errorf("%+v: %q, want %q first", tt.o, got, tt.want)
		}
	}
}

func cmpKey(o Options) string {
	if o.Key != "" {
		return o.Key
	}
	return DefaultKey
}

// TestWidgetShellKilled kills the shell while the search runs: zhist sees
// its input end and exits, rather than stay behind.
func TestWidgetShellKilled(t *testing.T) {
	bin := zhistBinary(t)
	if _, err := exec.LookPath("pgrep"); err != nil {
		t.Skip("pgrep is not found")
	}
	mark := fmt.Sprintf("zhist-killed-%d", time.Now().UnixNano())
	// The query is the line, which names this run
	typeKeys(t, bin, widgetHistory, []keys{
		{"print " + mark, mark},
		{"\x12", "scope: global"},
		{"", "kill"},
	})
	// It ran, to begin with
	running := func() bool {
		return exec.Command("pgrep", "-f", "search --zle --query print "+mark).Run() == nil
	}
	deadline := time.Now().Add(3 * time.Second)
	for running() {
		if time.Now().After(deadline) {
			t.Fatal("zhist is still running after its shell was killed")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestWidgetRemovesStalePipes checks that a search takes away the pipes a
// dead shell left, and leaves those of a live one.
func TestWidgetRemovesStalePipes(t *testing.T) {
	bin := zhistBinary(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(tmp, fmt.Sprintf("zhist.%d.1", dead.Process.Pid))
	live := filepath.Join(tmp, fmt.Sprintf("zhist.%d.1", os.Getpid()))
	for _, d := range []string{stale, live} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	typeKeys(t, bin, widgetHistory, []keys{{"\x12", "scope: global"}, {"\x1b", "ended"}})
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("%s is left: %v", stale, err)
	}
	if _, err := os.Stat(live); err != nil {
		t.Errorf("%s is gone: %v", live, err)
	}
}

// TestWidgetStopsMidFrame runs a zhist that stops in the middle of a line:
// the widget still gives up in a moment.
func TestWidgetStopsMidFrame(t *testing.T) {
	bin := t.TempDir()
	write(t, filepath.Join(bin, "zhist"), "#!/bin/sh\nprintf 's\\t0\\nq\\tpartial'\nexec sleep 30\n")
	if err := os.Chmod(filepath.Join(bin, "zhist"), 0o755); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	ran := typeKeys(t, bin, widgetHistory, []keys{
		{"print kept-8 >>$EXP/ran", "kept"},
		{"\x12", "did not answer"},
		{"\r", "<A 2> "},
	})
	if ran != "kept-8\n" {
		t.Errorf("ran %q", ran)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}

// TestWidgetCancelKeepsCursor starts a search with the cursor at the start
// of the line: after it is canceled, what is typed goes there.
func TestWidgetCancelKeepsCursor(t *testing.T) {
	bin := zhistBinary(t)
	for _, cancel := range []string{"\x1b", "\x03"} {
		ran := typeKeys(t, bin, widgetHistory, []keys{
			{" >>$EXP/ran", "ran"},
			{"\x01\x12", "scope: global"},
			{cancel, "ended"},
			{"print kept-9\r", "<A 2> "},
		})
		if ran != "kept-9\n" {
			t.Errorf("%q: ran %q", cancel, ran)
		}
	}
}

// TestWidgetLargePaste pastes far more than a query holds: the search keeps
// a part, and neither side waits on a full pipe. The paste goes in pieces,
// as a terminal sends it; one write of it all would overflow the pty's
// input queue.
func TestWidgetLargePaste(t *testing.T) {
	bin := zhistBinary(t)
	paste := []rune("\x1b[200~" + strings.Repeat("あいう", 1000) + "\x1b[201~")
	steps := []keys{{"\x12", "scope: global"}}
	for i := 0; i < len(paste); i += 300 {
		steps = append(steps, keys{string(paste[i:min(i+300, len(paste))]), "sleep 0.02"})
	}
	// ZLE redraws only what changed, so no text tells that the paste is in;
	// keys sent meanwhile wait their turn
	steps = append(steps, keys{"", "sleep 0.5"}, keys{"\x15oth\r\r", "<A 2> "})
	if ran := typeKeys(t, bin, widgetHistory, steps); ran != "other-42\n" {
		t.Errorf("ran %q", ran)
	}
}

// TestWidgetSlowPaste pastes a command and two newlines with a pause before
// the newlines: they are pasted text too, so nothing is accepted or run.
func TestWidgetSlowPaste(t *testing.T) {
	bin := zhistBinary(t)
	ran := typeKeys(t, bin, widgetHistory, []keys{
		{"\x12", "scope: global"},
		{"\x1b[200~print got", "sleep 0.4"},
		{"-42 >>$EXP/ran\n\n\x1b[201~", "sleep 0.4"},
		{"\x1b", "ended"},
		{"\r", "<A 2> "},
	})
	if ran != "" {
		t.Errorf("ran %q", ran)
	}
}

// TestWidgetSplitPasteEnd splits the end of a paste between two reads, and
// types Enter and more after it: those keys are the search's and ZLE's.
func TestWidgetSplitPasteEnd(t *testing.T) {
	bin := zhistBinary(t)
	for _, split := range [][2]string{{"\x1b[200~oth\x1b[20", "1~"}, {"\x1b[200~oth\x1b", "[201~"}} {
		ran := typeKeys(t, bin, widgetHistory, []keys{
			{"\x12", "scope: global"},
			{split[0], "sleep 0.3"},
			{split[1] + "\r; print tail >>$EXP/ran\r", "<A 2> "},
		})
		if ran != "other-42\ntail\n" {
			t.Errorf("%q: ran %q", split, ran)
		}
	}
}

// TestReadlineAfterExit has zhist write its last frame and exit before the
// widget reads: what it wrote is still read, not taken for no answer.
func TestReadlineAfterExit(t *testing.T) {
	dir := t.TempDir()
	script := Init(Options{NoBind: true}) + `
zmodload zsh/system zsh/datetime
mkfifo ` + dir + `/p
exec {fd}<>` + dir + `/p
print -r -- "s	1" >&$fd &
pid=$!
wait $pid
interrupted=0 _zhist_rbuf=
_zhist_readline $fd $(( EPOCHREALTIME + 2 )) && print -r -- "read: $REPLY"`
	out, err := exec.Command(zshPath(t), "-f", "-c", script).CombinedOutput()
	if err != nil || string(out) != "read: s\t1\n" {
		t.Errorf("%v: %q", err, out)
	}
}

// TestWidgetShowsWhyItFailed starts a search with no HISTFILE: zhist exits
// at once, and the widget says why without waiting out its 2 seconds.
func TestWidgetShowsWhyItFailed(t *testing.T) {
	bin := zhistBinary(t)
	start := time.Now()
	ran := typeKeys(t, bin, widgetHistory, []keys{
		{"unset HISTFILE\r", "<A 2> "},
		{"print kept-10 >>$EXP/ran", "kept"},
		{"\x12", "ZHIST_HISTFILE is not set"},
		{"\r", "<A 3> "},
	})
	if ran != "kept-10\n" {
		t.Errorf("ran %q", ran)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}

// TestWidgetTick changes the scope, whose title shows the three scopes for
// a moment: "scope: dir" comes back only when the widget sends the tick
// the frame asked for.
func TestWidgetTick(t *testing.T) {
	bin := zhistBinary(t)
	ran := typeKeys(t, bin, widgetHistory, []keys{
		{"\x12", "scope: global"},
		{"\x12\x12", "scope: dir"},
		{"\x1b", "ended"},
		{"print ticked >>$EXP/ran\r", "<A 2> "},
	})
	if ran != "ticked\n" {
		t.Errorf("ran %q", ran)
	}
}

// TestWidgetBackground checks that with a pair of themes, the default, the
// search takes the theme from the terminal's answer about its background,
// the light one here, whose title is #2E7DE9; and that neither the answers
// nor the keys typed while they are awaited go astray. The pty answers
// nothing: the answers are typed, as a terminal would send them.
func TestWidgetBackground(t *testing.T) {
	bin := zhistBinary(t)
	const light = "\x1b]11;rgb:ffff/ffff/ffff\x1b\\\x1b[?62;22c"
	for _, tt := range []struct {
		name  string
		steps []keys
		want  string
	}{
		{"light", []keys{{"\x12" + light, "raw 38;2;46;125;233"}, {"oth\r\r", "<A 2> "}}, "other-42\n"},
		// No answer by the deadline: what was typed meanwhile is kept
		{"no answer, typed at once", []keys{{"\x12got 41\r\r", "<A 2> "}}, "got-41\n"},
		{"no answer, typed after accept", []keys{{"\x12\r; print tail >>$EXP/ran\r", "<A 2> "}}, "日本語-2\ntail\n"},
		// Answers after the deadline are dropped, never typed
		{"late answer", []keys{{"\x12", "scope: global"}, {light + "oth\r\r", "<A 2> "}}, "other-42\n"},
		// Split by a slow link: its rest is waited for, not typed
		{"late answer, split", []keys{{"\x12", "scope: global"}, {"\x1b]11;rgb:ff", "sleep 0.2"}, {"ff/ffff/ffff\x1b\\\x1b[?62;22c" + "oth\r\r", "<A 2> "}}, "other-42\n"},
		{"late answer at the end", []keys{{"\x12", "scope: global"}, {"\x1b", "ended"}, {light + "print kept >>$EXP/ran\r", "<A 2> "}}, "kept\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if ran := typeKeysEnv(t, bin, "", []string{"ZHIST_TEST_ASKBG=1"}, widgetHistory, tt.steps); ran != tt.want {
				t.Errorf("ran %q, want %q", ran, tt.want)
			}
		})
	}
}

// TestWidgetBackgroundSilent checks that a shell whose terminal answered
// neither question asks no more, and waits no more, and that an answer to
// DA1 that comes late has it ask again: the second search opens at once,
// and the answer typed in the third is taken.
func TestWidgetBackgroundSilent(t *testing.T) {
	bin := zhistBinary(t)
	const light = "\x1b]11;rgb:ffff/ffff/ffff\x1b\\\x1b[?62;22c"
	ran := typeKeysEnv(t, bin, "", []string{"ZHIST_TEST_ASKBG=1"}, widgetHistory, []keys{
		{"\x12", "scope: global"},
		{"\x1b", "ended"},
		// Not asked: no deadline to wait, and the late DA1 below is dropped
		{"\x12", "scope: global"},
		{"\x1b[?62;22c\x1b", "ended"},
		// The answer is typed once the question is out. "ended" shows
		// before the search has read what is left: an answer typed with
		// ^R would be read there and dropped as a late one, and the search
		// that ^R starts would go unanswered
		{"\x12", "raw \x1b]11;?\a"},
		{light, "raw 38;2;46;125;233"},
		{"oth\r\r", "<A 2> "},
	})
	if ran != "other-42\n" {
		t.Errorf("ran %q", ran)
	}
}

// TestWidgetRestoresSignalKeys checks that the terminal's signal keys,
// off while the search is open so that ^C comes as a key, are back after
// it: ^C at the prompt then throws the line away, as zsh does on SIGINT.
func TestWidgetRestoresSignalKeys(t *testing.T) {
	bin := zhistBinary(t)
	for name, end := range map[string]string{"esc": "\x1b", "ctrl+c": "\x03", "enter": "\r"} {
		t.Run(name, func(t *testing.T) {
			// The search must have ended before the next keys: a widget
			// slow to read the end key would otherwise read it with them,
			// an esc as alt and the next key, and they would go into its
			// query. A slow runner took over a second
			ran := typeKeys(t, bin, widgetHistory, []keys{
				{"\x12", "scope: global"},
				{end, "ended"},
				{"\x15print bad >>$EXP/ran", "bad"},
				{"\x03", "<A 2> "},
				{"print good >>$EXP/ran\r", "<A 3> "},
			})
			if ran != "good\n" {
				t.Errorf("ran %q", ran)
			}
		})
	}
}

// TestWidgetCancelThenType sends ^C and what is typed next in one write, as
// a slow shell finds them: with ^C a key, the next keys come after it and
// go to the line, none to the search.
func TestWidgetCancelThenType(t *testing.T) {
	bin := zhistBinary(t)
	ran := typeKeys(t, bin, widgetHistory, []keys{
		{" >>$EXP/ran", "ran"},
		{"\x01\x12", "scope: global"},
		{"\x03print kept-9\r", "<A 2> "},
	})
	if ran != "kept-9\n" {
		t.Errorf("ran %q", ran)
	}
}

// TestWidgetCursorShape checks that the widget gives the terminal the
// cursor's shape each frame asks for in vim mode, a bar in insert and a
// block in normal, and the terminal's own back when the search ends. The
// driver leaves these sequences in, as they hold a space.
func TestWidgetCursorShape(t *testing.T) {
	bin := zhistBinary(t)
	ran := typeKeysWith(t, bin, "controls:\n  vim:\n    enabled: true\n", widgetHistory, []keys{
		{"\x12", "\x1b[6 q"},
		{"\x1b", "\x1b[2 q"},
		{"\x1b", "\x1b[0 q"},
		{"print shaped >>$EXP/ran\r", "<A 2> "},
	})
	if ran != "shaped\n" {
		t.Errorf("ran %q", ran)
	}
}
