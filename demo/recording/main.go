// recording makes a home for the recording in the README: git repositories
// with an origin, one with a worktree, a $HISTFILE of three weeks with the
// times extended_history writes, the records zhist would have made, and a
// .zshrc that sets zhist up. mise run demo builds it for Linux and runs it in
// the recording's container. Every repository, command and path is made up.
//
// Usage: recording HOME ZHIST
//
//	HOME   the directory to make the home in, replaced
//	ZHIST  the zhist binary the .zshrc puts on PATH
package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/babarot/zsh-history/internal/hash"
	"github.com/babarot/zsh-history/internal/records"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: recording HOME ZHIST")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2], time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "recording:", err)
		os.Exit(1)
	}
}

// place is where commands run: a directory under the home, and the
// repository zhist names it by, empty outside one.
type place struct {
	dir, repo string
	weight    int
	commands  []string
}

var places = []place{
	{"src/github.com/acme/rocket", "github.com/acme/rocket", 9, []string{
		"git status", "git pull --rebase", "git log --oneline --graph -n 20", "go test ./...",
		"go test -race ./internal/... -run 'TestFrame|TestScope'", "go build -o bin/rocket ./cmd/rocket",
		"make lint", "git diff --stat origin/main...", "gh pr create --draft --base main --title 'Add the scope bar'",
		"gh pr checks --watch", "git switch -c feat/day-headings", "golangci-lint run ./...",
		"go mod tidy && git diff go.mod go.sum", "git commit --amend --no-edit", "git push -u origin HEAD",
	}},
	{"src/github.com/acme/rocket/internal", "github.com/acme/rocket", 3, []string{
		"go test ./search/ -run TestLayout -v", "go vet ./...", "rg -l TODO",
	}},
	{"src/github.com/acme/rocket.wt/fix-auth", "github.com/acme/rocket", 2, []string{
		"git log --oneline main..", "git rebase origin/main", "go test ./auth/...",
	}},
	{"src/github.com/acme/web", "github.com/acme/web", 5, []string{
		"git status", "npm install", "npm run dev", "npm run build && npm run preview -- --port 4173",
		"npx vitest run src/components", "rg -n --hidden 'TODO|FIXME' --glob '!node_modules/**'",
		`curl -sS -H "Authorization: Bearer $TOKEN" https://api.example.com/v1/users?limit=50 | jq '.data[].email'`,
		`docker run --rm -it -v "$PWD:/src" -w /src node:22 npm test`,
	}},
	{"src/github.com/acme/infra", "github.com/acme/infra", 3, []string{
		"git pull", "make plan ENV=staging", "kubectl get pods -n payments -o wide | grep -v Running",
		"kubectl logs -f deploy/api -n payments --since=10m", "terraform plan -var-file=prod.tfvars -out=plan.out",
		"terraform apply plan.out",
	}},
	{"", "", 3, []string{
		"ls -la", "htop", "ssh -L 5432:db.internal:5432 bastion.example.com",
		"du -sh ~/Library/Caches/* | sort -h | tail",
	}},
	{"data/exports", "", 2, []string{
		"for f in *.json; do\n  jq '.items | length' \"$f\"\ndone", "python3 -m http.server 8000",
		`duckdb -c "select count(*) from 'events.parquet'"`,
	}},
}

// old is the history from before zhist was set up: no records.
var old = []string{
	"vim ~/.zshrc", "source ~/.zshrc", "git clone https://github.com/acme/rocket.git", "make", "make test",
	"ffmpeg -i input.mov -vf scale=1280:-2 -c:v libx264 -crf 23 output.mp4", "brew upgrade --greedy",
}

// origins are the repositories' origins, as git would have them.
var origins = map[string]string{
	"github.com/acme/rocket": "https://github.com/acme/rocket.git",
	"github.com/acme/web":    "git@github.com:acme/web.git",
	"github.com/acme/infra":  "https://github.com/acme/infra.git",
}

type entry struct {
	time int64
	text string
	at   *place
}

func run(home, zhist string, now time.Time) error {
	if err := os.RemoveAll(home); err != nil {
		return err
	}
	for _, p := range places {
		if err := os.MkdirAll(filepath.Join(home, p.dir), 0o755); err != nil {
			return err
		}
	}
	for _, repo := range []string{"rocket", "web", "infra"} {
		dir := filepath.Join(home, "src/github.com/acme", repo)
		if err := gitRepo(dir, origins["github.com/acme/"+repo]); err != nil {
			return err
		}
	}
	wt := filepath.Join(home, "src/github.com/acme/rocket.wt/fix-auth")
	if err := os.RemoveAll(wt); err != nil {
		return err
	}
	if err := git(filepath.Join(home, "src/github.com/acme/rocket"), "worktree", "add", "-q", "-b", "fix-auth", wt); err != nil {
		return err
	}

	// Three weeks of work, a day at a time, and older history before them
	r := rand.New(rand.NewPCG(7, 7))
	var entries []entry
	t := now.Add(-40 * 24 * time.Hour).Unix()
	for _, text := range old {
		t += 3600 + r.Int64N(2*86400)
		entries = append(entries, entry{t, text, nil})
	}
	var weights []int
	for _, p := range places {
		weights = append(weights, p.weight)
	}
	for day := 21; day >= 0; day-- {
		n := 8 + r.IntN(14)
		if day%7 == 2 || day%7 == 3 {
			n = r.IntN(3)
		}
		start := now.Add(-time.Duration(day)*24*time.Hour - 10*time.Hour).Unix()
		if day == 0 {
			start = now.Add(-4 * time.Hour).Unix()
		}
		for range n {
			when := start + r.Int64N(9*3600)
			if when >= now.Unix()-60 {
				continue
			}
			p := &places[pick(r, weights)]
			entries = append(entries, entry{when, p.commands[r.IntN(len(p.commands))], p})
		}
	}
	// The newest are what the recording types toward
	entries = append(entries,
		entry{now.Add(-25 * time.Minute).Unix(), "go test -race ./internal/... -run 'TestFrame|TestScope'", &places[0]},
		entry{now.Add(-6 * time.Minute).Unix(), "git log --oneline --graph -n 20", &places[0]},
		entry{now.Add(-2 * time.Minute).Unix(), "git status", &places[0]},
	)
	slices.SortStableFunc(entries, func(a, b entry) int { return int(a.time - b.time) })

	var hist []byte
	recs := []string{"v\t1"}
	for _, e := range entries {
		// The commands are ASCII, which zsh writes as it is
		hist = append(hist, fmt.Sprintf(": %d:0;%s\n", e.time, strings.ReplaceAll(e.text, "\n", "\\\n"))...)
		if e.at != nil {
			recs = append(recs, fmt.Sprintf("c\t%d\t%s\t%s\t%s", e.time, hash.Sum(e.text), records.Escape(filepath.Join(home, e.at.dir)), records.Escape(e.at.repo)))
		}
	}
	data := filepath.Join(home, ".local/share/zhist")
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(home, ".zsh_history"), hist, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(data, "records.tsv"), []byte(strings.Join(recs, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	zshrc := fmt.Sprintf(`path=(%s $path)
HISTFILE=$HOME/.zsh_history SAVEHIST=10000 HISTSIZE=10000
setopt extended_history share_history hist_ignore_space
autoload -Uz vcs_info
zstyle ':vcs_info:git:*' formats ' %%F{#BB9AF7}%%b%%f'
precmd() { vcs_info }
setopt prompt_subst
PS1=$'%%F{#7AA2F7}%%~%%f${vcs_info_msg_0_}\n%%F{#9ECE6A}❯%%f '
eval "$(zhist init zsh)"
cd ~/src/github.com/acme/rocket
`, filepath.Dir(zhist))
	return os.WriteFile(filepath.Join(home, ".zshrc"), []byte(zshrc), 0o644)
}

func pick(r *rand.Rand, weights []int) int {
	total := 0
	for _, w := range weights {
		total += w
	}
	n := r.IntN(total)
	for i, w := range weights {
		if n < w {
			return i
		}
		n -= w
	}
	return len(weights) - 1
}

func gitRepo(dir, origin string) error {
	if err := git(dir, "init", "-q", "-b", "main"); err != nil {
		return err
	}
	if err := git(dir, "remote", "add", "origin", origin); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+filepath.Base(dir)+"\n"), 0o644); err != nil {
		return err
	}
	if err := git(dir, "add", "-A"); err != nil {
		return err
	}
	return git(dir, "commit", "-q", "-m", "init")
}

func git(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=dev", "GIT_AUTHOR_EMAIL=dev@example.com",
		"GIT_COMMITTER_NAME=dev", "GIT_COMMITTER_EMAIL=dev@example.com", "GIT_CONFIG_GLOBAL=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return nil
}
