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

	"tether/internal/git"
	"tether/internal/hooks"
	"tether/internal/runner"
	"tether/internal/sessions"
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

func (r *demoRunner) NewSession(project string, settings runner.Settings, message runner.Message) (string, error) {
	if strings.TrimSpace(message.Text) == "" && len(message.Images) == 0 {
		return "", runner.ErrEmptyMessage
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
	r.hub.SetTetherProcess(project, sessionID, true)
	r.hub.SetActivity(project, sessionID, hooks.StatusWorking)
	go r.replyAfterDelay(project, sessionID, path, cwd, message.Text)
	return sessionID, nil
}

func (r *demoRunner) Send(project, session string, message runner.Message) error {
	if strings.TrimSpace(message.Text) == "" && len(message.Images) == 0 {
		return runner.ErrEmptyMessage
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
	r.hub.SetTetherProcess(project, session, true)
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
		"Demo mode reply to: **%s**\n\nIn a live Tether session, Claude Code runs in `%s` and streams tool calls, diffs, and responses here in real time.",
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
	return runner.ErrQueueItemNotFound
}

func (r *demoRunner) ClearQueue(_, _ string) {}

func (r *demoRunner) SendNext(_, _ string) error {
	return runner.ErrQueueEmpty
}

func (r *demoRunner) Configure(project, session string, settings runner.Settings) error {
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

func (r *demoRunner) Capabilities(_ string) (runner.Capabilities, error) {
	return runner.Capabilities{
		Commands: []runner.Command{
			{Name: "compact", Description: "Compact conversation history"},
			{Name: "review", Description: "Review uncommitted changes"},
			{Name: "test", Description: "Run the project test suite"},
		},
		Models: []runner.Model{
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

func (r *demoRunner) UsageLimits() (runner.PlanLimits, error) {
	now := time.Now()
	return runner.PlanLimits{
		SubscriptionType:    "Pro",
		RateLimitsAvailable: true,
		RateLimits: runner.RateLimits{
			FiveHour: &runner.RateLimitWindow{
				Utilization: 24,
				ResetsAt:    now.Add(2*time.Hour + 40*time.Minute).UTC().Format(time.RFC3339),
			},
			SevenDay: &runner.RateLimitWindow{
				Utilization: 41,
				ResetsAt:    now.Add(4*24*time.Hour + 6*time.Hour).UTC().Format(time.RFC3339),
			},
		},
	}, nil
}

func (r *demoRunner) StopAll() int {
	return 0
}

func (r *demoRunner) ClaudeVersion(_ context.Context) (string, string, error) {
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
					Name:   ".",
					Branch: "main",
					Ahead:  1,
					Files: []git.FileStatus{
						{Path: "src/components/Forecast.tsx", Status: "modified", Unstaged: true, Added: 7, Removed: 2},
						{Path: "src/components/Forecast.test.tsx", Status: "untracked", Unstaged: true, Added: 24, Removed: 0},
					},
				},
				{
					Name:   "packages/weather-core",
					Branch: "main",
					Files:  []git.FileStatus{},
				},
			},
			portfolioProjectID: {
				{
					Name:   ".",
					Branch: "main",
					Ahead:  1,
					Files: []git.FileStatus{
						{Path: "src/pages/Home.astro", Status: "modified", Staged: true, Added: 1, Removed: 1},
					},
				},
			},
			cliProjectID: {
				{
					Name:   ".",
					Branch: "main",
					Ahead:  1,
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
