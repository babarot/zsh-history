// recording makes a home for the recording in the README: git repositories
// with an origin, one with a worktree, a $HISTFILE of six weeks with the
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

// each is f of each of xs, to make the commands that differ by one part.
func each(f func(string) string, xs ...string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = f(x)
	}
	return out
}

// join is the lists one after another.
func join(lists ...[]string) []string { return slices.Concat(lists...) }

var (
	branches = []string{"feat/day-headings", "feat/scope-bar", "fix/paste-end", "fix/wide-glyphs", "chore/bump-deps"}
	goPkgs   = []string{"./internal/search", "./internal/history", "./internal/records", "./internal/app", "./internal/zsh"}
	goTests  = []string{"TestFrame", "TestScope", "TestLayout", "TestVim", "TestPaste", "TestMouse", "TestDayHeadings"}
	commits  = []string{"Add the scope bar", "Fix the paste end split in two", "Keep the cursor row in view", "Count wide glyphs as two cells", "Bump golang.org/x/text"}
	shas     = []string{"3f9c2ab", "a41d7e0", "e07b113", "9bd04c6"}
	k8sNS    = []string{"payments", "auth", "web", "monitoring"}
	k8sApps  = []string{"api", "worker", "gateway"}
	tfEnvs   = []string{"staging", "prod"}
	tfMods   = []string{"module.gke", "module.cloudsql", "module.iam", "google_storage_bucket.assets"}
	hosts    = []string{"bastion.example.com", "build-01.internal", "db-replica.internal"}
	webTests = []string{"src/components/DataTable.test.tsx", "src/lib/date.test.ts", "src/routes/login.test.tsx", "src/hooks/useDebounce.test.ts"}
	e2eSpecs = []string{"tests/login.spec.ts", "tests/checkout.spec.ts", "tests/settings.spec.ts"}
	uiPkgs   = []string{"@acme/ui", "@acme/icons", "@acme/tokens"}
	pyTests  = []string{"test_loader", "test_features", "test_schema", "not slow"}
)

var places = []place{
	{"src/github.com/acme/rocket", "github.com/acme/rocket", 10, join(
		[]string{
			"git status", "git pull --rebase", "git fetch --prune", "git stash", "git stash pop", "git add -p", "git add .",
			"git log --oneline --graph -n 20", "git log --stat -n 5", "git log -p -- internal/search/look.go",
			"git diff", "git diff --staged", "git diff --stat origin/main...", "git commit --amend --no-edit",
			"git restore --staged .", "git rebase -i origin/main", "git rebase --continue",
			"git grep -n 'flashUntil'", "git grep -n 'func (m \\*Model)' -- '*.go'", "git blame -L 120,160 internal/search/look.go",
			"go test ./...", "go test -race ./...", "go test -cover ./...", "go test -count=1 ./internal/zsh -run TestWidget -v",
			"go test -race ./internal/... -run 'TestFrame|TestScope'", "go build -o bin/rocket ./cmd/rocket",
			"go run ./cmd/rocket --help", "go mod tidy && git diff go.mod go.sum", "go get -u ./... && go mod tidy",
			"dlv test ./internal/search -- -test.run TestLayout", "mise run test", "mise run lint", "mise run build",
			"golangci-lint run ./...", "gh pr create --draft --base main --title 'Add the scope bar'", "gh pr checks --watch",
			"gh pr view --web", "gh pr merge --squash --delete-branch", "gh run list --limit 5", "gh run watch",
			"gh issue list --label bug",
		},
		each(func(b string) string { return "git switch -c " + b }, branches...),
		each(func(b string) string { return "git push -u origin " + b }, branches...),
		each(func(m string) string { return "git commit -m '" + m + "'" }, commits...),
		each(func(c string) string { return "git cherry-pick " + c }, shas...),
		each(func(t string) string { return "go test ./internal/search -run " + t + " -v" }, goTests...),
		each(func(p string) string { return "go test -race " + p }, goPkgs...),
	)},
	{"src/github.com/acme/rocket/internal", "github.com/acme/rocket", 2, join(
		[]string{"go vet ./...", "git grep -n TODO", "ls -la search"},
		each(func(t string) string { return "go test ./search/ -run " + t + " -v" }, goTests[:4]...),
	)},
	{"src/github.com/acme/rocket.wt/fix-auth", "github.com/acme/rocket", 3, []string{
		"git log --oneline main..", "git rebase origin/main", "git status", "git diff main...", "git push --force-with-lease",
		"go test ./auth/...", "go test ./auth/... -run TestRefresh -v", "go test -race ./auth/... -count=3",
		"go test ./auth/... -run 'TestToken|TestSession'", "gh pr create --base main --title 'Refresh tokens before they expire'",
	}},
	{"src/github.com/acme/web", "github.com/acme/web", 9, join(
		[]string{
			"git status", "git pull", "git switch main", "git add -p", "git diff --stat",
			"pnpm install", "pnpm dev", "pnpm dev --port 3001", "pnpm build", "pnpm build && pnpm start",
			"pnpm lint", "pnpm lint --fix", "pnpm format", "pnpm typecheck", "pnpm test", "pnpm test --coverage",
			"pnpm test:e2e", "pnpm test:e2e --headed", "pnpm exec playwright show-report", "pnpm storybook",
			"pnpm add zod react-hook-form @hookform/resolvers", "pnpm add -D vitest @testing-library/react jsdom",
			"pnpm up --latest --interactive", "pnpm why react-dom", "pnpm dlx shadcn@latest add dialog",
			"npx tsc --noEmit -p tsconfig.app.json", "npx eslint --fix 'src/**/*.{ts,tsx}'", "npx prettier --write .",
			"rm -rf node_modules .next && pnpm install", "open http://localhost:3000",
			`curl -sS -H "Authorization: Bearer $TOKEN" https://api.example.com/v1/users?limit=50 | jq '.data[].email'`,
			`curl -sS https://api.example.com/v1/health | jq .`,
		},
		each(func(f string) string { return "pnpm test " + f }, webTests...),
		each(func(f string) string { return "pnpm exec playwright test " + f + " --debug" }, e2eSpecs...),
	)},
	{"src/github.com/acme/ui", "github.com/acme/ui", 4, join(
		[]string{
			"git status", "git pull --rebase", "pnpm install", "pnpm storybook", "pnpm build-storybook",
			"pnpm changeset", "pnpm changeset version", "pnpm -r build", "pnpm -r test", "pnpm turbo run lint --filter=...[origin/main]",
			"npx chromatic --project-token=$CHROMATIC_TOKEN",
		},
		each(func(p string) string { return "pnpm --filter " + p + " build" }, uiPkgs...),
		each(func(p string) string { return "pnpm --filter " + p + " test --watch" }, uiPkgs...),
	)},
	{"src/github.com/acme/docs", "github.com/acme/docs", 2, []string{
		"pnpm astro dev", "pnpm astro build", "pnpm astro check", "pnpm preview", "git add . && git commit -m 'Update the install guide'",
	}},
	{"src/github.com/acme/infra", "github.com/acme/infra", 9, join(
		[]string{
			"git pull", "git status", "git diff", "make plan ENV=staging", "make stg-logs",
			"terraform init -upgrade", "terraform fmt -recursive", "terraform validate", "terraform state list | grep google_sql",
			"terraform output -json | jq '.cluster_endpoint.value'", "TF_LOG=DEBUG terraform plan -var-file=staging.tfvars 2>&1 | tee plan.log",
			"terraform plan -var-file=prod.tfvars -out=plan.out", "terraform apply plan.out",
			"terraform import google_storage_bucket.assets acme-assets-prod",
			"gcloud auth login", "gcloud auth application-default login", "gcloud config set project acme-staging",
			"gcloud config set project acme-prod", "gcloud container clusters get-credentials prod-cluster --region asia-northeast1",
			"gcloud run deploy api --source . --region asia-northeast1", "gcloud run services list --region asia-northeast1",
			"gcloud run services logs read api --region asia-northeast1 --limit 100",
			`gcloud logging read 'resource.type="k8s_container" AND severity>=ERROR' --freshness=1h --limit 50`,
			"gcloud sql connect acme-db --user=postgres", "gcloud builds list --limit 5",
			"gcloud artifacts docker images list asia-northeast1-docker.pkg.dev/acme-prod/app",
			"gcloud compute ssh build-01 --zone asia-northeast1-b --tunnel-through-iap",
			"helm upgrade --install api ./charts/api -n payments -f values/prod.yaml", "helm history api -n payments",
			"helm rollback api 41 -n payments", "kubectl config use-context gke_acme-prod_asia-northeast1_prod-cluster",
			"kubectl get nodes", "kubectl top pods -A --sort-by=memory | head",
			"kubectl get events -n payments --sort-by=.lastTimestamp | tail -20", "kubectl describe pod -l app=api -n payments",
			"kubectl logs -l app=worker -n payments --tail=200", "kubectl logs deploy/api -n payments -c istio-proxy --since=5m",
			"stern api -n payments --since 5m", "kubectl exec -it deploy/api -n payments -- sh",
		},
		each(func(e string) string { return "terraform workspace select " + e }, tfEnvs...),
		each(func(m string) string { return "terraform plan -target=" + m + " -var-file=prod.tfvars" }, tfMods...),
		each(func(m string) string { return "terraform apply -target=" + m + " -var-file=staging.tfvars" }, tfMods[:2]...),
		each(func(n string) string { return "kubectl get pods -n " + n + " -o wide" }, k8sNS...),
		each(func(a string) string { return "kubectl logs -f deploy/" + a + " -n payments --since=10m" }, k8sApps...),
		each(func(a string) string { return "kubectl rollout restart deploy/" + a + " -n payments" }, k8sApps...),
		each(func(a string) string { return "kubectl rollout status deploy/" + a + " -n payments" }, k8sApps...),
		each(func(a string) string { return "kubectl port-forward svc/" + a + " 8080:80 -n payments" }, k8sApps[:2]...),
	)},
	{"src/github.com/acme/cli", "github.com/acme/cli", 3, []string{
		"git status", "git pull --rebase", "cargo build --release", "cargo test", "cargo test parser:: -- --nocapture",
		"cargo clippy --all-targets -- -D warnings", "cargo fmt --check", "cargo run -- sync --dry-run ~/notes",
		"cargo add clap --features derive", "./target/release/acme sync --verbose",
	}},
	{"src/github.com/acme/pipeline", "github.com/acme/pipeline", 3, join(
		[]string{
			"git status", "uv sync", "uv run pytest -x --lf", "uv run python -m pipeline.train --epochs 20 --lr 3e-4",
			"uv run ruff check --fix .", "uv run mypy src", "docker compose up -d", "docker compose up -d postgres",
			"docker compose logs -f worker", "docker compose exec postgres psql -U postgres", "docker compose down -v",
			"docker exec -it pipeline-worker-1 sh",
		},
		each(func(k string) string { return "uv run pytest -k '" + k + "'" }, pyTests...),
	)},
	{"", "", 4, join(
		[]string{
			"ls -la", "htop", "du -sh ~/Library/Caches/* | sort -h | tail", "brew update && brew upgrade",
			"brew install jq ripgrep fd", "tmux attach -t work", "ghq get github.com/acme/ui", "ghq get github.com/acme/docs",
			"dig +short api.example.com", "lsof -i :3000", "kill -9 $(lsof -t -i :3000)", "vim ~/.zshrc", "source ~/.zshrc",
			"ssh -L 5432:db.internal:5432 bastion.example.com", "gcloud components update",
		},
		each(func(h string) string { return "ssh " + h }, hosts...),
	)},
	{"data/exports", "", 2, []string{
		"for f in *.json; do\n  jq '.items | length' \"$f\"\ndone", "python3 -m http.server 8000",
		`duckdb -c "select count(*) from 'events.parquet'"`, "wc -l *.csv",
		"jq -c '.items[] | {id, status}' export-2026-11.json | sort | uniq -c",
	}},
}

// old is the history from before zhist was set up: no records.
var old = []string{
	"vim ~/.zshrc", "source ~/.zshrc", "git clone https://github.com/acme/rocket.git", "make", "make test",
	"ffmpeg -i input.mov -vf scale=1280:-2 -c:v libx264 -crf 23 output.mp4", "brew upgrade --greedy",
	"git clone git@github.com:acme/web.git", "git clone https://github.com/acme/infra.git", "nvm install 22",
	"python3 -m venv .venv && source .venv/bin/activate", "pip install -r requirements.txt", "docker system prune -af",
	"git config --global pull.rebase true", "ssh-keygen -t ed25519 -C dev@example.com",
}

// origins are the repositories' origins, as git would have them.
var origins = map[string]string{
	"github.com/acme/rocket":   "https://github.com/acme/rocket.git",
	"github.com/acme/web":      "git@github.com:acme/web.git",
	"github.com/acme/infra":    "https://github.com/acme/infra.git",
	"github.com/acme/cli":      "git@github.com:acme/cli.git",
	"github.com/acme/pipeline": "https://github.com/acme/pipeline.git",
	"github.com/acme/ui":       "git@github.com:acme/ui.git",
	"github.com/acme/docs":     "https://github.com/acme/docs.git",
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
	for _, repo := range []string{"rocket", "web", "ui", "docs", "infra", "cli", "pipeline"} {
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

	// Six weeks of work, a day at a time, and older history before them
	r := rand.New(rand.NewPCG(7, 7))
	var entries []entry
	t := now.Add(-75 * 24 * time.Hour).Unix()
	for _, text := range old {
		t += 3600 + r.Int64N(2*86400)
		entries = append(entries, entry{t, text, nil})
	}
	var weights []int
	for _, p := range places {
		weights = append(weights, p.weight)
	}
	for day := 42; day >= 0; day-- {
		n := 20 + r.IntN(30)
		if day%7 == 2 || day%7 == 3 {
			n = r.IntN(5)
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
	// (pnpm in web, go test in the worktree, terraform in infra), so that
	// each shows at the top of its list
	at := func(dir string) *place {
		for i := range places {
			if places[i].dir == dir {
				return &places[i]
			}
		}
		panic("no place " + dir)
	}
	recent := []struct {
		ago  time.Duration
		text string
		dir  string
	}{
		{48 * time.Minute, "pnpm test src/components/DataTable.test.tsx", "src/github.com/acme/web"},
		{35 * time.Minute, "go test ./auth/... -run TestRefresh -v", "src/github.com/acme/rocket.wt/fix-auth"},
		{22 * time.Minute, "pnpm dev", "src/github.com/acme/web"},
		{14 * time.Minute, "terraform plan -var-file=prod.tfvars -out=plan.out", "src/github.com/acme/infra"},
		{9 * time.Minute, "kubectl logs -f deploy/api -n payments --since=10m", "src/github.com/acme/infra"},
		{2 * time.Minute, "git status", "src/github.com/acme/rocket"},
	}
	for _, e := range recent {
		entries = append(entries, entry{now.Add(-e.ago).Unix(), e.text, at(e.dir)})
	}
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
