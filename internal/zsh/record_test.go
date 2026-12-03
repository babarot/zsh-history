package zsh

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/babarot/zsh-history/internal/hash"
	"github.com/babarot/zsh-history/internal/histfile"
	"github.com/babarot/zsh-history/internal/records"
)

// The options of babarot's dotfiles, and a hook that keeps some commands
// out of $HISTFILE the two ways zshaddhistory can.
const zshrc = `HISTFILE=$EXP/hist; SAVEHIST=1000; HISTSIZE=1000
setopt extended_history share_history hist_ignore_space hist_reduce_blanks hist_ignore_dups hist_save_nodups hist_expire_dups_first hist_no_store hist_no_functions
# The prompt counts the precmds, so that the driver knows which prompt it
# sees: hist_verify redraws the prompt with the expanded line
setopt prompt_subst
typeset -i _prompts=0
_count() { (( _prompts++ )) }
precmd_functions=(_count)
PS1='<$WHO $_prompts> '
# Else zle writes an escape after the prompt
unset zle_bracketed_paste
autoload -Uz add-zsh-hook
_reject() { [[ $1 == *REJECT* ]] && return 1; [[ $1 == *MEMONLY* ]] && return 2; return 0 }
add-zsh-hook zshaddhistory _reject
source $EXP/init.zsh
`

// drive runs interactive shells A and B in ptys and types each step's
// command into its shell, waiting for the prompt after each.
const drive = `zmodload zsh/zpty zsh/datetime
setopt extended_glob
E=$1; shift
# waitfor reads shell $1 until what it read ends in prompt $2, escape
# sequences aside, for at most 10 seconds, and else says what it read
waitfor() {
  local buf= chunk
  local -F t0=$EPOCHREALTIME
  while (( EPOCHREALTIME - t0 < 10 )); do
    if zpty -r -t $1 chunk; then
      buf+=$chunk
      [[ ${buf//$'\e'\[[0-9;?]#[a-zA-Z]/} == *"$2" ]] && return 0
    else
      sleep 0.02
    fi
  done
  print -ru2 -- "no prompt ${(q)2} from $1; it said ${(q)buf}"
  return 1
}
typeset -A n
for w in A B; do
  # -d: not the system's rc files, which on a CI runner ask about compinit
  zpty -b $w env EXP=$E WHO=$w ZDOTDIR=$E XDG_DATA_HOME=$E/data HOME=$E TERM=dumb zsh -d -i
  n[$w]=1
  waitfor $w "<$w $n[$w]> " || exit 1
done
while (( $# )); do
  print -ru2 -- "typing into $1: ${(q)2}"
  # -n and the newline here, since zpty -w sends nothing for ""
  zpty -n -w $1 "$2"$'\n'
  # A line ending in a newline is two Enters, each with a precmd
  (( n[$1] += 1 ))
  [[ $2 == *$'\n' ]] && (( n[$1] += 1 ))
  waitfor $1 "<$1 $n[$1]> " || exit 1
  shift 2
done
# Read each shell's output to its end, after its last prompt
for w in A B; do
  zpty -w $w exit
  while zpty -r $w out; do :; done
done
zpty -d A B
`

type step struct{ shell, command string }

// typeInto starts two shells with the init code in a fresh home and types
// the steps into them, and returns the home.
func typeInto(t *testing.T, steps []step) string {
	t.Helper()
	zsh := zshPath(t)
	home := tempHome(t)
	write(t, filepath.Join(home, ".zshrc"), zshrc)
	write(t, filepath.Join(home, "init.zsh"), Init(Options{}))
	args := []string{"-f", "-c", drive, "zsh", home}
	for _, s := range steps {
		args = append(args, s.shell, s.command)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, zsh, args...)
	cmd.Dir = home
	// The shells find the hash function's zhist on no PATH; they need none
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("zsh: %v: %s", err, out)
	}
	return home
}

// tempHome is a directory removed after the test, once the shells, which
// may save their history after their terminal closes, are done with it.
func tempHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "zhist-home-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for range 50 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Errorf("could not remove %s", dir)
	})
	home, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func readRecords(t *testing.T, home string) records.Records {
	t.Helper()
	rec, err := records.Read(filepath.Join(home, "data/zhist/records.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Skipped != 0 {
		t.Errorf("%d lines are not records", rec.Skipped)
	}
	return rec
}

func TestRecord(t *testing.T) {
	steps := []step{
		{"A", "cd /"},
		{"A", "echo a1"},
		{"B", "echo b1"},
		{"A", " echo secret"},
		{"A", "echo a2"},
		{"A", "echo REJECT"},
		{"A", "echo a3"},
		{"A", "echo MEMONLY"},
		{"A", "echo a4"},
		{"B", "echo a4"},
		{"A", "fc -l -1 >/dev/null"},
		{"A", "echo   sp   aced  "},
		{"A", "echo dup"},
		{"B", "echo b2"},
		{"A", "echo dup"},
		{"A", "for x in 1; do\necho $x\ndone"},
		{"A", "echo \\\ncontinued"},
		{"A", "echo 'in \\\nquotes'"},
		{"A", "echo last-a"},
		{"B", "echo last-b"},
	}
	home := typeInto(t, steps)
	rec := readRecords(t, home)
	runs := map[string][]records.Run{}
	for _, r := range rec.Runs {
		runs[r.Hash] = append(runs[r.Hash], r)
	}
	for command, want := range map[string]struct {
		n   int
		dir string
	}{
		"cd /":    {1, home},
		"echo a1": {1, "/"},
		"echo b1": {1, home},
		"echo a2": {1, "/"},
		"echo a3": {1, "/"},
		// zsh keeps it in memory, not in $HISTFILE; gc drops its record
		"echo MEMONLY": {1, "/"},
		// Run in each shell, in its directory
		"echo a4": {2, ""},
		// As zsh saved it, blanks reduced
		"echo sp aced": {1, "/"},
		// Run twice, with another shell's line between
		"echo dup":                      {2, "/"},
		"echo b2":                       {1, home},
		"for x in 1; do\necho $x\ndone": {1, "/"},
		// zsh drops the backslash and newline outside quotes
		"echo continued":       {1, "/"},
		"echo 'in \\\nquotes'": {1, "/"},
		// Not saved by zsh
		"echo secret":         {0, ""},
		" echo secret":        {0, ""},
		"echo REJECT":         {0, ""},
		"fc -l -1 >/dev/null": {0, ""},
		"echo   sp   aced  ":  {0, ""},
		// The last command of a shell is never settled
		"echo last-a": {0, ""},
		"echo last-b": {0, ""},
	} {
		got := runs[hash.Sum(command)]
		if len(got) != want.n {
			t.Errorf("%q: %d records, want %d", command, len(got), want.n)
			continue
		}
		for _, r := range got {
			if want.dir != "" && r.Dir != want.dir {
				t.Errorf("%q: run in %q, want %q", command, r.Dir, want.dir)
			}
			if r.Repo != "" {
				t.Errorf("%q: in repository %q, want none", command, r.Repo)
			}
		}
	}
	if len(rec.Runs) != 15 {
		t.Errorf("%d records, want 15", len(rec.Runs))
	}
	for path, mode := range map[string]os.FileMode{"data/zhist": 0o700 | os.ModeDir, "data/zhist/records.tsv": 0o600, "data/zhist/records.lock": 0o600} {
		fi, err := os.Stat(filepath.Join(home, path))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode() != mode {
			t.Errorf("%s is %v, want %v", path, fi.Mode(), mode)
		}
	}
}

// TestRecordPlace checks what is recorded as the place: the directory the
// command started in, escaped, and the repository.
func TestRecordPlace(t *testing.T) {
	steps := []step{
		{"A", "mkdir -p $'r/a\\tb\\\\c' && print '[remote \"origin\"]\\n\\turl = git@github.com:x/r.git' > r/config && mkdir r/.git && mv r/config r/.git/"},
		{"A", "cd r/a*"},
		{"A", "echo in-repo"},
		{"A", "cd ~"},
		{"A", "echo done"},
	}
	home := typeInto(t, steps)
	rec := readRecords(t, home)
	byHash := map[string]records.Run{}
	for _, r := range rec.Runs {
		byHash[r.Hash] = r
	}
	dir := filepath.Join(home, "r", "a\tb\\c")
	for command, want := range map[string]records.Run{
		// cd records where it started
		"cd r/a*":      {Dir: home},
		"echo in-repo": {Dir: dir, Repo: "github.com/x/r"},
		"cd ~":         {Dir: dir, Repo: "github.com/x/r"},
	} {
		got, ok := byHash[hash.Sum(command)]
		if !ok {
			t.Errorf("%q: no record", command)
			continue
		}
		if got.Dir != want.Dir || got.Repo != want.Repo {
			t.Errorf("%q: %q in %q, want %q in %q", command, got.Dir, got.Repo, want.Dir, want.Repo)
		}
	}
}

// TestRecordAtOnce has shells append at the same time, and checks that no
// line is mixed with another or lost.
func TestRecordAtOnce(t *testing.T) {
	zsh := zshPath(t)
	data := t.TempDir()
	const shells, each = 8, 200
	script := Init(Options{}) + `
for i in {1..` + fmt.Sprint(each) + `}; do
  _zhist_record $EPOCHSECONDS "command $1 $i" /dir/$1/$i/` + strings.Repeat("x", 200) + ` github.com/x/$1 $(( i % 256 ))
done`
	var wg sync.WaitGroup
	errs := make(chan error, shells)
	for s := range shells {
		wg.Go(func() {
			cmd := exec.Command(zsh, "-f", "-c", script, "zsh", fmt.Sprint(s))
			cmd.Env = append(os.Environ(), "XDG_DATA_HOME="+data)
			if out, err := cmd.CombinedOutput(); err != nil {
				errs <- fmt.Errorf("%w: %s", err, out)
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	rec, err := records.Read(filepath.Join(data, "zhist/records.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	// Shells making the file at once may each write the version line
	if rec.Skipped >= shells || len(rec.Runs) != shells*each {
		t.Errorf("%d records and %d other lines, want %d records", len(rec.Runs), rec.Skipped, shells*each)
	}
}

func TestNoRecord(t *testing.T) {
	if strings.Contains(Init(Options{NoRecord: true}), "add-zsh-hook precmd _zhist_precmd") {
		t.Error("the record hook is in the code with NoRecord")
	}
}

func TestRecordHistoryIgnore(t *testing.T) {
	home := typeInto(t, []step{
		{"A", "HISTORY_IGNORE='(echo ign*|pwd)'"},
		{"A", "echo ignored"},
		{"A", "pwd"},
		{"A", "echo kept"},
		{"A", "echo last"},
	})
	got := map[string]bool{}
	for _, r := range readRecords(t, home).Runs {
		got[r.Hash] = true
	}
	for command, want := range map[string]bool{"echo ignored": false, "pwd": false, "echo kept": true} {
		if got[hash.Sum(command)] != want {
			t.Errorf("%q recorded: %v, want %v", command, !want, want)
		}
	}
}

// TestRecordLockHeld checks that a shell drops the record, and does not
// keep its prompt waiting, while gc holds the lock.
func TestRecordLockHeld(t *testing.T) {
	zsh := zshPath(t)
	data := t.TempDir()
	dir := filepath.Join(data, "zhist")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "records.lock"), "")
	script := `zmodload zsh/system zsh/datetime
zsystem flock -f fd ` + filepath.Join(dir, "records.lock") + `
print locked
read -t 5 _
`
	holder := exec.Command(zsh, "-f", "-c", script)
	stdin, err := holder.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stdin.Close()
		_ = holder.Wait()
	}()
	buf := make([]byte, 7)
	if _, err := stdout.Read(buf); err != nil || string(buf) != "locked\n" {
		t.Fatalf("the holder said %q, %v", buf, err)
	}
	cmd := exec.Command(zsh, "-f", "-c", Init(Options{})+`
t0=$EPOCHREALTIME
_zhist_record $EPOCHSECONDS "echo x" /dir ""
print -r -- $(( EPOCHREALTIME - t0 ))`)
	cmd.Env = append(os.Environ(), "XDG_DATA_HOME="+data)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var waited float64
	if _, err := fmt.Sscan(string(out), &waited); err != nil || waited > 1 {
		t.Errorf("waited %q seconds", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "records.tsv")); !os.IsNotExist(err) {
		t.Errorf("records.tsv was written while the lock was held: %v", err)
	}
}

func TestEscapeMatchesGo(t *testing.T) {
	inputs := []string{"", "/plain", "/a\tb", "/a\nb", `/a\b`, `/a\tb`, "\\\t\n\\n", "/日本 語"}
	script := Init(Options{}) + `
for s in "$@"; do _zhist_escape "$s"; print -r -- "[$REPLY]"; done`
	out, err := exec.Command(zshPath(t), append([]string{"-f", "-c", script, "zsh"}, inputs...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var want strings.Builder
	for _, s := range inputs {
		want.WriteString("[" + records.Escape(s) + "]\n")
	}
	if string(out) != want.String() {
		t.Errorf("zsh escaped to\n%s\nGo to\n%s", out, want.String())
	}
}

// TestRecordEverySaved types the lines a user does, and checks that every
// command zsh saved to $HISTFILE, but the last of each shell, has a record
// whose hash is that of the text histfile reads back.
func TestRecordEverySaved(t *testing.T) {
	steps := []step{
		{"A", "setopt hist_verify"},
		{"A", "echo p1"},
		// An empty line takes no number
		{"A", ""},
		{"A", "   "},
		{"A", "echo p2"},
		// hist_verify: the first Enter only expands into the line, which
		// the second runs
		{"A", "echo again !$\n"},
		{"B", "echo b1"},
		{"A", "docker run \\\n  --rm \\\n  -it x"},
		{"A", "curl x/a\\\nb \\\n -o f"},
		{"A", "echo 'in \\\nq' \\\n out"},
		{"A", "cat <<EOF\nline\nEOF"},
		{"B", "echo b2"},
		{"A", "echo 日本語   ok"},
		{"A", "cd .."},
		{"A", "cd .."},
		{"A", ""},
		{"A", "echo last-a"},
		{"B", "echo last-b"},
	}
	home := typeInto(t, steps)
	saved, err := histfile.Read(filepath.Join(home, "hist"))
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]bool{}
	for _, r := range readRecords(t, home).Runs {
		recorded[r.Hash] = true
	}
	for _, text := range saved {
		last := text == "echo last-a" || text == "echo last-b" || text == "exit"
		if got := recorded[hash.Sum(text)]; got == last {
			t.Errorf("%q in $HISTFILE: recorded %v, want %v", text, got, !last)
		}
	}
	if t.Failed() {
		data, _ := os.ReadFile(filepath.Join(home, "hist"))
		t.Logf("$HISTFILE:\n%s", data)
	}
	if len(saved) < 14 {
		t.Errorf("$HISTFILE has %d commands: %q", len(saved), saved)
	}
}

// TestRecordPlaceOfRepeat checks that a command saved where a refused one
// with the same text was, or folded into it by hist_ignore_dups, is
// recorded with the place of the run zsh saved.
func TestRecordPlaceOfRepeat(t *testing.T) {
	home := typeInto(t, []step{
		{"A", "mkdir -p x/y/z && cd x/y/z"},
		{"A", "_once() { [[ $1 == 'cd ..'* && -z $_refused ]] && { _refused=1; return 1 }; return 0 }; add-zsh-hook zshaddhistory _once"},
		// Refused, from x/y/z; then saved in its number, from x/y
		{"A", "cd .."},
		{"A", "cd .."},
		{"A", "echo between"},
		// Folded by hist_ignore_dups: the second, from x
		{"A", "pwd"},
		{"A", "cd /"},
		{"A", "pwd"},
		{"A", "echo last"},
	})
	byHash := map[string][]string{}
	for _, r := range readRecords(t, home).Runs {
		byHash[r.Hash] = append(byHash[r.Hash], r.Dir)
	}
	for command, want := range map[string][]string{
		"cd ..": {filepath.Join(home, "x/y")},
		"pwd":   {filepath.Join(home, "x"), "/"},
	} {
		if got := byHash[hash.Sum(command)]; !slices.Equal(got, want) {
			t.Errorf("%q: run in %q, want %q", command, got, want)
		}
	}
}

// TestRecordStatus checks that each command is recorded with its exit
// status: that of the whole line, as zsh gives it to each precmd hook, even
// after a hook before zhist's returned another.
func TestRecordStatus(t *testing.T) {
	home := typeInto(t, []step{
		{"A", "_three() { return 3 }; precmd_functions=(_three $precmd_functions)"},
		{"A", "true"},
		{"A", "false"},
		{"A", "(exit 7)"},
		{"A", "false | true"},
		{"A", "true; false"},
		{"A", "sh -c 'kill -TERM $$'"},
		// Folded by hist_ignore_dups: recorded with the second run's status
		{"A", "[[ ! -e f ]] && touch f"},
		{"A", "[[ ! -e f ]] && touch f"},
		{"A", "echo last"},
	})
	byHash := map[string][]int{}
	for _, r := range readRecords(t, home).Runs {
		if !r.HasStatus {
			t.Errorf("%s: no status", r.Hash)
		}
		byHash[r.Hash] = append(byHash[r.Hash], r.Status)
	}
	for command, want := range map[string][]int{
		"true":                    {0},
		"false":                   {1},
		"(exit 7)":                {7},
		"false | true":            {0},
		"true; false":             {1},
		"sh -c 'kill -TERM $$'":   {143},
		"[[ ! -e f ]] && touch f": {1},
	} {
		if got := byHash[hash.Sum(command)]; !slices.Equal(got, want) {
			t.Errorf("%q: status %v, want %v", command, got, want)
		}
	}
}

// TestRecordPending checks what the widget passes as the command not
// settled yet: nothing before the first command, and else the c line the
// hook appends once the next command settles it. One zsh did not save is
// passed too, and matches no command of $HISTFILE. The capture runs in
// another directory and a later second than the command it captures, so
// that a line built from the capture's own place would not pass.
func TestRecordPending(t *testing.T) {
	const capture = `cd $EXP; _zhist_pending; print -r -- "$REPLY" >>$EXP/pending`
	home := typeInto(t, []step{
		{"A", capture},
		{"A", "cd /"},
		{"A", "sleep 1; echo one"},
		{"A", capture},
		{"A", "cd /"},
		{"A", "sleep 1; false"},
		{"A", capture},
		{"A", " echo secret"},
		{"A", capture},
		{"A", "echo last"},
	})
	data, err := os.ReadFile(filepath.Join(home, "pending"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 4 || lines[0] != "" {
		t.Fatalf("pending %q, want 4 lines, the first empty", lines)
	}
	recorded := map[string]records.Run{}
	for _, r := range readRecords(t, home).Runs {
		recorded[r.Hash] = r
	}
	saved, err := histfile.ReadTimedUntil(filepath.Join(home, "hist"), 0)
	if err != nil {
		t.Fatal(err)
	}
	inHistfile := map[string]bool{}
	for _, c := range saved {
		inHistfile[hash.Sum(c.Text)] = true
	}
	for i, command := range []string{"sleep 1; echo one", "sleep 1; false", ""} {
		p, err := records.Parse(strings.NewReader(lines[i+1] + "\n"))
		if err != nil || len(p.Runs) != 1 || p.Skipped != 0 {
			t.Errorf("pending %q is not one run: %v", lines[i+1], err)
			continue
		}
		got := p.Runs[0]
		if command == "" {
			if inHistfile[got.Hash] {
				t.Errorf("pending %q is of a command in $HISTFILE", lines[i+1])
			}
			continue
		}
		if want, ok := recorded[got.Hash]; !ok || got.Hash != hash.Sum(command) || !reflect.DeepEqual(got, want) {
			t.Errorf("pending of %q: %+v, recorded %+v", command, got, want)
		}
	}
}
