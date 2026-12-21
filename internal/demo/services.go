package demo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/git"
	"ducorin/internal/hooks"
	"ducorin/internal/sessions"
)

type demoRunner struct {
	ctx          context.Context
	sessionsRoot string
	library      *sessions.Library
	hub          *hooks.Hub

	mutex sync.Mutex
	runs  map[string]hooks.Run
}

func newDemoRunner(ctx context.Context, sessionsRoot string, library *sessions.Library, hub *hooks.Hub) *demoRunner {
	return &demoRunner{
		ctx:          ctx,
		sessionsRoot: sessionsRoot,
		library:      library,
		hub:          hub,
		runs:         map[string]hooks.Run{},
	}
}

func (r *demoRunner) Manifest() agent.Manifest { return agent.Claude() }

func (r *demoRunner) NewSession(project string, settings agent.Settings, message agent.Message) (string, error) {
	if strings.TrimSpace(message.Text) == "" && len(message.Images) == 0 {
		return "", agent.ErrEmptyMessage
	}
	dir := filepath.Join(r.sessionsRoot, project)
	if _, err := os.Stat(dir); err != nil {
		return "", sessions.ErrNotFound
	}
	sessionID := randomUUID()
	path := filepath.Join(dir, sessionID+".jsonl")
	cwd := projectCwd(project)
	now := time.Now()
	if err := writeJSONL(path, []sampleLine{userLine("u-"+randomID(), now, cwd, message.Text)}, now); err != nil {
		return "", err
	}
	r.hub.SetDucorinProcess(project, sessionID, true)
	r.hub.SetActivity(project, sessionID, hooks.StatusWorking)
	go r.replyAfterDelay(project, sessionID, path, cwd, message.Text)
	return sessionID, nil
}

func (r *demoRunner) Send(project, session string, message agent.Message) error {
	if strings.TrimSpace(message.Text) == "" && len(message.Images) == 0 {
		return agent.ErrEmptyMessage
	}
	path, err := r.library.SessionPath(project, session)
	if err != nil {
		return err
	}
	cwd := projectCwd(project)
	now := time.Now()
	if err := appendJSONL(path, []sampleLine{userLine("u-"+randomID(), now, cwd, message.Text)}); err != nil {
		return err
	}
	r.hub.SetDucorinProcess(project, session, true)
	r.hub.SetActivity(project, session, hooks.StatusWorking)
	go r.replyAfterDelay(project, session, path, cwd, message.Text)
	return nil
}

func (r *demoRunner) replyAfterDelay(project, session, path, cwd, prompt string) {
	select {
	case <-time.After(1200 * time.Millisecond):
	case <-r.ctx.Done():
		return
	}
	reply := fmt.Sprintf(
		"Demo mode reply to: **%s**\n\nIn a live Ducorin session, Claude Code runs in `%s` and streams tool calls, diffs, and responses here in real time.",
		strings.TrimSpace(prompt),
		cwd,
	)
	now := time.Now()
	_ = appendJSONL(path, []sampleLine{
		assistantTextLine(
			"a-"+randomID(),
			now,
			cwd,
			"req-"+randomID(),
			"claude-sonnet-4-6",
			usageMap(420, 95, 1100, 0),
			reply,
		),
	})
	r.hub.SetActivity(project, session, hooks.StatusIdle)
}

func (r *demoRunner) Interrupt(_, _ string) error {
	return nil
}

func (r *demoRunner) RemoveQueued(_, _, _ string) error {
	return agent.ErrQueueItemNotFound
}

func (r *demoRunner) ClearQueue(_, _ string) {}

func (r *demoRunner) SendNext(_, _ string) error {
	return agent.ErrQueueEmpty
}

func (r *demoRunner) Configure(project, session string, settings agent.Settings) error {
	key := project + "/" + session
	r.mutex.Lock()
	run := r.runs[key]
	run.Model = settings.Model
	run.Mode = settings.Mode
	run.Effort = settings.Effort
	r.runs[key] = run
	r.mutex.Unlock()
	r.hub.SetRun(project, session, run)
	return nil
}

func (r *demoRunner) Adopt(_, _ string) {}

func (r *demoRunner) Capabilities(_ string) (agent.Capabilities, error) {
	return agent.Capabilities{
		Commands: []agent.Command{
			{Name: "compact", Description: "Compact conversation history"},
			{Name: "review", Description: "Review uncommitted changes"},
			{Name: "test", Description: "Run the project test suite"},
		},
		Models: []agent.Model{
			{
				Value:                 "claude-sonnet-4-6",
				DisplayName:           "Sonnet 4.6",
				Description:           "Fast everyday coding model",
				SupportedEffortLevels: []string{"low", "medium", "high"},
				SupportsAutoMode:      true,
			},
			{
				Value:                 "claude-opus-4-6",
				DisplayName:           "Opus 4.6",
				Description:           "Deep reasoning for complex tasks",
				SupportedEffortLevels: []string{"low", "medium", "high", "max"},
				SupportsAutoMode:      true,
			},
		},
	}, nil
}

func (r *demoRunner) Files(project, query string) ([]string, error) {
	all := demoFilesForProject(project)
	if query == "" {
		return all, nil
	}
	lower := strings.ToLower(query)
	var matched []string
	for _, f := range all {
		if strings.Contains(strings.ToLower(f), lower) {
			matched = append(matched, f)
		}
	}
	return matched, nil
}

func (r *demoRunner) UsageLimits() (agent.PlanLimits, error) {
	now := time.Now()
	return agent.PlanLimits{
		SubscriptionType:    "Pro",
		RateLimitsAvailable: true,
		RateLimits: agent.RateLimits{
			FiveHour: &agent.RateLimitWindow{
				Utilization: 24,
				ResetsAt:    now.Add(2*time.Hour + 40*time.Minute).UTC().Format(time.RFC3339),
			},
			SevenDay: &agent.RateLimitWindow{
				Utilization: 41,
				ResetsAt:    now.Add(4*24*time.Hour + 6*time.Hour).UTC().Format(time.RFC3339),
			},
		},
	}, nil
}

func (r *demoRunner) StopAll() int {
	return 0
}

func (r *demoRunner) Version(_ context.Context) (string, string, error) {
	return "(demo)", "2.1.202 (demo)", nil
}

func projectCwd(project string) string {
	switch project {
	case weatherProjectID:
		return "/Users/demo/Developer/weather-pulse"
	case portfolioProjectID:
		return "/Users/demo/Developer/portfolio-site"
	case cliProjectID:
		return "/Users/demo/Developer/gitsnap-cli"
	default:
		return "/Users/demo/Developer/" + project
	}
}

func demoFilesForProject(project string) []string {
	switch project {
	case weatherProjectID:
		return []string{"src/App.tsx", "src/components/Forecast.tsx", "src/components/Forecast.test.tsx", "src/api/weather.ts", "package.json"}
	case portfolioProjectID:
		return []string{"src/pages/Home.astro", "src/pages/rss.xml.ts", "src/styles/global.css", "astro.config.mjs"}
	case cliProjectID:
		return []string{"cmd/root.go", "cmd/status.go", "internal/render/table.go", "go.mod"}
	default:
		return []string{"README.md"}
	}
}

type demoGit struct {
	mutex sync.Mutex
	repos map[string][]git.RepoStatus
	diffs map[string]map[string]map[string]git.FileDiff
}

func newDemoGit() *demoGit {
	return &demoGit{
		repos: map[string][]git.RepoStatus{
			weatherProjectID: {
				{
					Name:       ".",
					Branch:     "main",
					Upstream:   "origin/main",
					HasRemote:  true,
					StashCount: 1,
					Ahead:      1,
					Files: []git.FileStatus{
						{Path: "src/components/Forecast.tsx", Status: "modified", Unstaged: true, Added: 7, Removed: 2},
						{Path: "src/components/Forecast.test.tsx", Status: "untracked", Unstaged: true, Added: 24, Removed: 0},
					},
				},
				{
					Name:      "packages/weather-core",
					Branch:    "main",
					Upstream:  "origin/main",
					HasRemote: true,
					Files:     []git.FileStatus{},
				},
			},
			portfolioProjectID: {
				{
					Name:      ".",
					Branch:    "main",
					Upstream:  "origin/main",
					HasRemote: true,
					Ahead:     1,
					Files: []git.FileStatus{
						{Path: "src/pages/Home.astro", Status: "modified", Staged: true, Added: 1, Removed: 1},
					},
				},
			},
			cliProjectID: {
				{
					Name:      ".",
					Branch:    "main",
					Upstream:  "origin/main",
					HasRemote: true,
					Ahead:     1,
					Files: []git.FileStatus{
						{Path: "cmd/status.go", Status: "modified", Unstaged: true, Added: 5, Removed: 1},
					},
				},
			},
		},
		diffs: map[string]map[string]map[string]git.FileDiff{
			weatherProjectID: {
				".": {
					"src/components/Forecast.tsx": {
						Path:    "src/components/Forecast.tsx",
						Status:  "modified",
						Added:   7,
						Removed: 2,
						Hunks: []sessions.Hunk{
							{
								OldStart: 1,
								OldLines: 4,
								NewStart: 1,
								NewLines: 8,
								Lines: []string{
									"-export function Forecast({ days }: { days: Day[] }) {",
									"-  return <div>{days.length} days</div>",
									"+export function Forecast({ days, unit }: { days: Day[]; unit: 'C' | 'F' }) {",
									"+  const formatTemp = (c: number) => (unit === 'F' ? Math.round((c * 9) / 5 + 32) : Math.round(c))",
									"+  return (",
									"+    <div className=\"forecast-grid\">",
									"+      {days.map((d) => <ForecastBar key={d.date} day={d} temp={formatTemp(d.tempC)} unit={unit} />)}",
									"+    </div>",
									"+  )",
									" }",
								},
							},
						},
					},
					"src/components/Forecast.test.tsx": {
						Path:    "src/components/Forecast.test.tsx",
						Status:  "untracked",
						Added:   24,
						Removed: 0,
						Hunks: []sessions.Hunk{
							{
								OldStart: 0,
								OldLines: 0,
								NewStart: 1,
								NewLines: 6,
								Lines: []string{
									"+import { render, screen } from '@testing-library/react'",
									"+import { Forecast } from './Forecast'",
									"+",
									"+test('renders Celsius and Fahrenheit', () => {",
									"+  render(<Forecast days={[{ date: 'Mon', tempC: 20 }]} unit='F' />)",
									"+  expect(screen.getByText('68°F')).toBeInTheDocument()",
									"+})",
								},
							},
						},
					},
				},
			},
			portfolioProjectID: {
				".": {
					"src/pages/Home.astro": {
						Path:    "src/pages/Home.astro",
						Status:  "modified",
						Added:   1,
						Removed: 1,
						Hunks: []sessions.Hunk{
							{
								OldStart: 12,
								OldLines: 2,
								NewStart: 12,
								NewLines: 2,
								Lines: []string{
									"-<img src=\"/hero.png\" alt=\"Workspace\" />",
									"+<img src=\"/hero.avif\" alt=\"Workspace\" fetchpriority=\"high\" decoding=\"async\" width=\"1200\" height=\"720\" />",
								},
							},
						},
					},
				},
			},
			cliProjectID: {
				".": {
					"cmd/status.go": {
						Path:    "cmd/status.go",
						Status:  "modified",
						Added:   5,
						Removed: 1,
						Hunks: []sessions.Hunk{
							{
								OldStart: 28,
								OldLines: 3,
								NewStart: 28,
								NewLines: 6,
								Lines: []string{
									"-func printStatus(report Status) error {",
									"+func printStatus(report Status, jsonOutput bool) error {",
									"+  if jsonOutput {",
									"+    return json.NewEncoder(os.Stdout).Encode(report)",
									"+  }",
									"   return renderTable(report)",
									" }",
								},
							},
						},
					},
				},
			},
		},
	}
}

func (g *demoGit) Status(project string) (git.Status, error) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repos := g.repos[project]
	out := make([]git.RepoStatus, len(repos))
	for i, repo := range repos {
		repo.Files = slices.Clone(repo.Files)
		out[i] = repo
	}
	return git.Status{Repos: out}, nil
}

func (g *demoGit) Diff(project, repo, path string) (git.FileDiff, error) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	if projectDiffs, ok := g.diffs[project]; ok {
		if repoDiffs, ok := projectDiffs[repo]; ok {
			if diff, ok := repoDiffs[path]; ok {
				return diff, nil
			}
		}
	}
	return git.FileDiff{}, git.ErrInvalidPath
}

func (g *demoGit) Commit(project, repoName, message string, files []string) (git.CommitResult, error) {
	if strings.TrimSpace(message) == "" {
		return git.CommitResult{}, git.ErrEmptyMessage
	}
	if len(files) == 0 {
		return git.CommitResult{}, git.ErrNoFiles
	}
	selected := map[string]bool{}
	for _, f := range files {
		selected[f] = true
	}
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repos := g.repos[project]
	for i := range repos {
		if repos[i].Name != repoName {
			continue
		}
		remaining := []git.FileStatus{}
		for _, f := range repos[i].Files {
			if !selected[f.Path] {
				remaining = append(remaining, f)
			}
		}
		repos[i].Files = remaining
		return git.CommitResult{
			Output: fmt.Sprintf("[%s 8f3a1c2] %s\n %d file(s) changed", repos[i].Branch, strings.TrimSpace(message), len(files)),
		}, nil
	}
	return git.CommitResult{}, git.ErrInvalidRepo
}

func (g *demoGit) SuggestMessage(_ context.Context, project, repoName string, files []string) (git.CommitMessage, error) {
	if len(files) == 0 {
		return git.CommitMessage{}, git.ErrNoFiles
	}
	g.mutex.Lock()
	defer g.mutex.Unlock()
	found := false
	for _, repo := range g.repos[project] {
		if repo.Name == repoName {
			found = true
			break
		}
	}
	if !found {
		return git.CommitMessage{}, git.ErrInvalidRepo
	}
	switch project {
	case weatherProjectID:
		return git.CommitMessage{
			Message: "Support Celsius and Fahrenheit forecast temperatures\n\n- Add temperature unit formatting to Forecast\n- Cover Fahrenheit rendering in component tests",
		}, nil
	case portfolioProjectID:
		return git.CommitMessage{
			Message: "Use AVIF hero image with explicit dimensions",
		}, nil
	default:
		return git.CommitMessage{
			Message: fmt.Sprintf("Update %d selected file(s)", len(files)),
		}, nil
	}
}

func (g *demoGit) findRepoLocked(project, repoName string) (*git.RepoStatus, bool) {
	repos := g.repos[project]
	for i := range repos {
		if repos[i].Name == repoName {
			return &repos[i], true
		}
	}
	return nil, false
}

func (g *demoGit) Branches(project, repoName string) (git.BranchesResult, error) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repo, ok := g.findRepoLocked(project, repoName)
	if !ok {
		return git.BranchesResult{}, git.ErrInvalidRepo
	}
	return git.BranchesResult{
		Current: repo.Branch,
		Local: []git.Branch{
			{
				Name:     "main",
				Current:  repo.Branch == "main",
				Upstream: "origin/main",
				Ahead:    repo.Ahead,
				Behind:   repo.Behind,
				Subject:  "Merge pull request #14 from demo/forecast-grid",
				Date:     "2026-12-16T18:20:00Z",
			},
			{
				Name:     "feature/forecast-units",
				Current:  repo.Branch == "feature/forecast-units",
				Upstream: "origin/feature/forecast-units",
				Subject:  "Add Celsius/Fahrenheit toggle to Forecast",
				Date:     "2026-12-15T14:05:00Z",
			},
			{
				Name:    "fix/mobile-scroll",
				Current: repo.Branch == "fix/mobile-scroll",
				Subject: "Preserve scroll position on diff refresh",
				Date:    "2026-12-12T09:45:00Z",
			},
		},
		Remote: []git.RemoteBranch{
			{Name: "origin/main"},
			{Name: "origin/feature/forecast-units"},
		},
	}, nil
}

func (g *demoGit) Checkout(project, repoName, branch string, create bool) (git.CommandResult, error) {
	if branch == "" || strings.HasPrefix(branch, "-") {
		return git.CommandResult{}, git.ErrInvalidBranch
	}
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repo, ok := g.findRepoLocked(project, repoName)
	if !ok {
		return git.CommandResult{}, git.ErrInvalidRepo
	}
	localName := strings.TrimPrefix(branch, "origin/")
	repo.Branch = localName
	if create {
		repo.Upstream = ""
		repo.Ahead = 0
		repo.Behind = 0
		return git.CommandResult{Output: fmt.Sprintf("Switched to a new branch '%s'", localName)}, nil
	}
	return git.CommandResult{Output: fmt.Sprintf("Switched to branch '%s'", localName)}, nil
}

func (g *demoGit) Sync(project, repoName, action string) (git.CommandResult, error) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repo, ok := g.findRepoLocked(project, repoName)
	if !ok {
		return git.CommandResult{}, git.ErrInvalidRepo
	}
	switch action {
	case "fetch":
		return git.CommandResult{Output: "Fetching origin"}, nil
	case "pull":
		repo.Behind = 0
		return git.CommandResult{Output: "Already up to date."}, nil
	case "push":
		repo.Ahead = 0
		if repo.Upstream == "" {
			repo.Upstream = "origin/" + repo.Branch
		}
		return git.CommandResult{Output: fmt.Sprintf("To origin\n   main -> %s", repo.Branch)}, nil
	default:
		return git.CommandResult{}, git.ErrInvalidAction
	}
}

func demoCommits(branch string) []git.Commit {
	return []git.Commit{
		{
			Hash:      "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678",
			ShortHash: "a1b2c3d",
			Parents:   []string{"b2c3d4e5f60718293a4b5c6d7e8f901234567890", "c3d4e5f60718293a4b5c6d7e8f90123456789012"},
			Refs: []git.CommitRef{
				{Name: branch, Kind: "head"},
				{Name: "origin/main", Kind: "remote"},
			},
			Author:  "Alex Rivera",
			Date:    "2026-12-16T18:20:00Z",
			Subject: "Merge pull request #14 from demo/forecast-grid",
		},
		{
			Hash:      "c3d4e5f60718293a4b5c6d7e8f90123456789012",
			ShortHash: "c3d4e5f",
			Parents:   []string{"b2c3d4e5f60718293a4b5c6d7e8f901234567890"},
			Refs: []git.CommitRef{
				{Name: "feature/forecast-units", Kind: "branch"},
			},
			Author:  "Samira Chen",
			Date:    "2026-12-15T14:05:00Z",
			Subject: "Add Celsius/Fahrenheit toggle to Forecast",
		},
		{
			Hash:      "b2c3d4e5f60718293a4b5c6d7e8f901234567890",
			ShortHash: "b2c3d4e",
			Parents:   []string{"d4e5f60718293a4b5c6d7e8f9012345678901234"},
			Refs:      []git.CommitRef{{Name: "v1.2.0", Kind: "tag"}},
			Author:    "Alex Rivera",
			Date:      "2026-12-14T11:30:00Z",
			Subject:   "Release v1.2.0",
		},
		{
			Hash:      "d4e5f60718293a4b5c6d7e8f9012345678901234",
			ShortHash: "d4e5f60",
			Parents:   []string{},
			Refs:      []git.CommitRef{},
			Author:    "Alex Rivera",
			Date:      "2026-12-10T09:00:00Z",
			Subject:   "Initial commit",
		},
	}
}

func (g *demoGit) Log(project, repoName string, limit, skip int) (git.LogResult, error) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repo, ok := g.findRepoLocked(project, repoName)
	if !ok {
		return git.LogResult{}, git.ErrInvalidRepo
	}
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	if skip < 0 {
		skip = 0
	}
	all := demoCommits(repo.Branch)
	if skip >= len(all) {
		return git.LogResult{Commits: []git.Commit{}, HasMore: false}, nil
	}
	end := skip + limit
	hasMore := false
	if end < len(all) {
		hasMore = true
	} else {
		end = len(all)
	}
	return git.LogResult{Commits: all[skip:end], HasMore: hasMore}, nil
}

func (g *demoGit) CommitDetail(project, repoName, hash string) (git.CommitDetail, error) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repo, ok := g.findRepoLocked(project, repoName)
	if !ok {
		return git.CommitDetail{}, git.ErrInvalidRepo
	}
	if len(hash) < 7 {
		return git.CommitDetail{}, git.ErrInvalidHash
	}
	for _, c := range demoCommits(repo.Branch) {
		if strings.HasPrefix(c.Hash, hash) {
			return git.CommitDetail{
				Hash:    c.Hash,
				Subject: c.Subject,
				Body:    "Updated forecast layout and unit formatting.",
				Author:  c.Author,
				Date:    c.Date,
				Parents: c.Parents,
				Files: []git.CommitFile{
					{Path: "src/components/Forecast.tsx", Status: "modified", Added: 14, Removed: 3},
					{Path: "src/api/weather.ts", Status: "modified", Added: 4, Removed: 1},
				},
			}, nil
		}
	}
	return git.CommitDetail{}, git.ErrInvalidHash
}

func (g *demoGit) Stage(project, repoName string, files []string) (git.CommandResult, error) {
	if len(files) == 0 {
		return git.CommandResult{}, git.ErrNoFiles
	}
	selected := map[string]bool{}
	for _, f := range files {
		selected[f] = true
	}
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repo, ok := g.findRepoLocked(project, repoName)
	if !ok {
		return git.CommandResult{}, git.ErrInvalidRepo
	}
	for i := range repo.Files {
		if selected[repo.Files[i].Path] {
			repo.Files[i].Staged = true
			repo.Files[i].Unstaged = false
		}
	}
	return git.CommandResult{}, nil
}

func (g *demoGit) Unstage(project, repoName string, files []string) (git.CommandResult, error) {
	if len(files) == 0 {
		return git.CommandResult{}, git.ErrNoFiles
	}
	selected := map[string]bool{}
	for _, f := range files {
		selected[f] = true
	}
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repo, ok := g.findRepoLocked(project, repoName)
	if !ok {
		return git.CommandResult{}, git.ErrInvalidRepo
	}
	for i := range repo.Files {
		if selected[repo.Files[i].Path] {
			repo.Files[i].Staged = false
			repo.Files[i].Unstaged = true
		}
	}
	return git.CommandResult{}, nil
}

func (g *demoGit) Discard(project, repoName string, files []string) (git.CommandResult, error) {
	if len(files) == 0 {
		return git.CommandResult{}, git.ErrNoFiles
	}
	selected := map[string]bool{}
	for _, f := range files {
		selected[f] = true
	}
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repo, ok := g.findRepoLocked(project, repoName)
	if !ok {
		return git.CommandResult{}, git.ErrInvalidRepo
	}
	remaining := make([]git.FileStatus, 0, len(repo.Files))
	for _, f := range repo.Files {
		if !selected[f.Path] {
			remaining = append(remaining, f)
		}
	}
	repo.Files = remaining
	return git.CommandResult{}, nil
}

func (g *demoGit) Stash(project, repoName, action, message string) (git.CommandResult, error) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	repo, ok := g.findRepoLocked(project, repoName)
	if !ok {
		return git.CommandResult{}, git.ErrInvalidRepo
	}
	switch action {
	case "push":
		repo.StashCount++
		repo.Files = []git.FileStatus{}
		if strings.TrimSpace(message) != "" {
			return git.CommandResult{Output: fmt.Sprintf("Saved working directory and index state On %s: %s", repo.Branch, message)}, nil
		}
		return git.CommandResult{Output: fmt.Sprintf("Saved working directory and index state WIP on %s", repo.Branch)}, nil
	case "pop":
		if repo.StashCount > 0 {
			repo.StashCount--
		}
		return git.CommandResult{Output: "Dropped refs/stash@{0}"}, nil
	default:
		return git.CommandResult{}, git.ErrInvalidAction
	}
}

func randomID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func randomUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	e := hex.EncodeToString(b)
	return e[:8] + "-" + e[8:12] + "-" + e[12:16] + "-" + e[16:20] + "-" + e[20:]
}
