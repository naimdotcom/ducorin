package demo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"ducorin/internal/hooks"
	"ducorin/internal/store"
)

const (
	weatherProjectID   = "-Users-demo-Developer-weather-pulse"
	weatherSessionID   = "demo-weather-1"
	weatherSession2ID  = "demo-weather-2"
	portfolioProjectID = "-Users-demo-Developer-portfolio-site"
	portfolioSessionID = "demo-portfolio-1"
	portfolioSession2  = "demo-portfolio-2"
	cliProjectID       = "-Users-demo-Developer-gitsnap-cli"
	cliSessionID       = "demo-cli-1"
	cliSession2ID      = "demo-cli-2"
)

type sampleLine struct {
	Type          string          `json:"type"`
	UUID          string          `json:"uuid"`
	Timestamp     string          `json:"timestamp"`
	RequestID     string          `json:"requestId,omitempty"`
	Cwd           string          `json:"cwd,omitempty"`
	Entrypoint    string          `json:"entrypoint,omitempty"`
	AITitle       string          `json:"aiTitle,omitempty"`
	Message       json.RawMessage `json:"message,omitempty"`
	ToolUseResult json.RawMessage `json:"toolUseResult,omitempty"`
}

func seedProjects(sessionsRoot string, now time.Time) error {
	if err := writeWeatherSessions(sessionsRoot, now); err != nil {
		return err
	}
	if err := writePortfolioSessions(sessionsRoot, now); err != nil {
		return err
	}
	return writeCLISessions(sessionsRoot, now)
}

func resetWeatherActiveSession(sessionsRoot string, now time.Time) error {
	dir := filepath.Join(sessionsRoot, weatherProjectID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	cwd := "/Users/demo/Developer/weather-pulse"
	t0 := now.Add(-14 * time.Minute)
	lines := []sampleLine{
		userLine("w1-u1", t0, cwd, "Add a 5-day forecast chart and a °C / °F unit toggle to the dashboard."),
		assistantTextLine("w1-a1", t0.Add(18*time.Second), cwd, "req-w1-1", "claude-sonnet-4-6",
			usageMap(1840, 420, 1200, 0),
			"I'll inspect the current weather card and add:\n\n1. A responsive **5-day forecast** bar chart\n2. A persistent `°C` / `°F` temperature unit toggle\n\nLet me read `src/components/Forecast.tsx` first."),
		assistantToolUseLine("w1-tu1", t0.Add(22*time.Second), cwd, "req-w1-2", "claude-sonnet-4-6",
			usageMap(2100, 110, 1800, 0),
			"tool-w1-1", "Read", map[string]any{"file_path": "src/components/Forecast.tsx"}),
		toolResultLine("w1-tr1", t0.Add(24*time.Second), cwd, "tool-w1-1",
			"export function Forecast({ days }: { days: Day[] }) {\n  return <div>{days.length} days</div>\n}", nil),
		assistantToolUseLine("w1-tu2", t0.Add(45*time.Second), cwd, "req-w1-3", "claude-sonnet-4-6",
			usageMap(2650, 580, 2400, 0),
			"tool-w1-2", "Edit", map[string]any{
				"file_path":  "src/components/Forecast.tsx",
				"old_string": "export function Forecast({ days }: { days: Day[] }) {",
				"new_string": "export function Forecast({ days, unit }: { days: Day[]; unit: 'C' | 'F' }) {",
			}),
		toolResultLine("w1-tr2", t0.Add(47*time.Second), cwd, "tool-w1-2",
			"Updated src/components/Forecast.tsx",
			map[string]any{
				"structuredPatch": []map[string]any{
					{
						"oldStart": 1,
						"oldLines": 4,
						"newStart": 1,
						"newLines": 8,
						"lines": []string{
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
			}),
		assistantTextLine("w1-a2", t0.Add(62*time.Second), cwd, "req-w1-4", "claude-sonnet-4-6",
			usageMap(3120, 390, 2900, 0),
			"Updated `Forecast.tsx` with the unit conversion helper:\n\n```tsx\nconst formatTemp = (c: number) =>\n  unit === 'F' ? Math.round((c * 9) / 5 + 32) : Math.round(c)\n```\n\nNext I'll run the component test suite to verify both `°C` and `°F` rendering."),
	}
	path := filepath.Join(dir, weatherSessionID+".jsonl")
	return writeJSONL(path, lines, now.Add(-2*time.Minute))
}

func appendWeatherContinuation(sessionsRoot string, now time.Time) error {
	path := filepath.Join(sessionsRoot, weatherProjectID, weatherSessionID+".jsonl")
	cwd := "/Users/demo/Developer/weather-pulse"
	lines := []sampleLine{
		assistantToolUseLine("w1-tu3", now, cwd, "req-w1-5", "claude-sonnet-4-6",
			usageMap(3400, 140, 3100, 0),
			"tool-w1-3", "Bash", map[string]any{"command": "npm test -- --run"}),
		toolResultLine("w1-tr3", now.Add(500*time.Millisecond), cwd, "tool-w1-3", "",
			map[string]any{
				"stdout": " ✓ src/components/Forecast.test.tsx (4 tests) 38ms\n\n Test Files  1 passed (1)\n      Tests  4 passed (4)",
				"stderr": "",
			}),
		assistantTextLine("w1-a3", now.Add(time.Second), cwd, "req-w1-6", "claude-sonnet-4-6",
			usageMap(3850, 310, 3300, 0),
			"All **4 tests** in `Forecast.test.tsx` passed.\n\n- `°C` default renders rounded metric values\n- `°F` toggle converts highs/lows and updates chart labels\n- Unit preference persists in `localStorage`"),
	}
	return appendJSONL(path, lines)
}

func writeWeatherSessions(sessionsRoot string, now time.Time) error {
	if err := resetWeatherActiveSession(sessionsRoot, now); err != nil {
		return err
	}
	dir := filepath.Join(sessionsRoot, weatherProjectID)
	cwd := "/Users/demo/Developer/weather-pulse"
	t := now.AddDate(0, 0, -4)
	lines := []sampleLine{
		userLine("w2-u1", t, cwd, "Add a fallback city when browser geolocation is denied."),
		assistantTextLine("w2-a1", t.Add(25*time.Second), cwd, "req-w2-1", "claude-sonnet-4-6",
			usageMap(2200, 610, 1400, 0),
			"Added a graceful fallback to San Francisco (`37.7749, -122.4194`) when `navigator.geolocation` returns `PERMISSION_DENIED`, along with a subtle banner so users can pick any city manually."),
	}
	return writeJSONL(filepath.Join(dir, weatherSession2ID+".jsonl"), lines, t)
}

func writePortfolioSessions(sessionsRoot string, now time.Time) error {
	dir := filepath.Join(sessionsRoot, portfolioProjectID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	cwd := "/Users/demo/Developer/portfolio-site"
	t1 := now.AddDate(0, 0, -2)
	lines1 := []sampleLine{
		userLine("p1-u1", t1, cwd, "Improve Lighthouse LCP on the hero section."),
		assistantToolUseLine("p1-tu1", t1.Add(15*time.Second), cwd, "req-p1-1", "claude-opus-4-6",
			usageMap(4100, 220, 2600, 0),
			"tool-p1-1", "Edit", map[string]any{"file_path": "src/pages/Home.astro"}),
		toolResultLine("p1-tr1", t1.Add(18*time.Second), cwd, "tool-p1-1", "Updated src/pages/Home.astro",
			map[string]any{
				"structuredPatch": []map[string]any{
					{
						"oldStart": 12,
						"oldLines": 2,
						"newStart": 12,
						"newLines": 2,
						"lines": []string{
							"-<img src=\"/hero.png\" alt=\"Workspace\" />",
							"+<img src=\"/hero.avif\" alt=\"Workspace\" fetchpriority=\"high\" decoding=\"async\" width=\"1200\" height=\"720\" />",
						},
					},
				},
			}),
		assistantTextLine("p1-a1", t1.Add(30*time.Second), cwd, "req-p1-2", "claude-opus-4-6",
			usageMap(4500, 480, 3100, 0),
			"Switched the hero image to **AVIF** with `fetchpriority=\"high\"` and explicit dimensions to eliminate layout shift."),
	}
	if err := writeJSONL(filepath.Join(dir, portfolioSessionID+".jsonl"), lines1, t1); err != nil {
		return err
	}

	t2 := now.AddDate(0, 0, -12)
	lines2 := []sampleLine{
		userLine("p2-u1", t2, cwd, "Add an RSS feed endpoint for blog posts."),
		assistantTextLine("p2-a1", t2.Add(40*time.Second), cwd, "req-p2-1", "claude-sonnet-4-6",
			usageMap(2900, 740, 1500, 0),
			"Created `src/pages/rss.xml.ts` sorted by `publishedAt` descending and linked it from the base `<head>`."),
	}
	return writeJSONL(filepath.Join(dir, portfolioSession2+".jsonl"), lines2, t2)
}

func writeCLISessions(sessionsRoot string, now time.Time) error {
	dir := filepath.Join(sessionsRoot, cliProjectID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	cwd := "/Users/demo/Developer/gitsnap-cli"
	t1 := now.AddDate(0, 0, -7)
	lines1 := []sampleLine{
		userLine("c1-u1", t1, cwd, "Add a --json flag to `gitsnap status`."),
		assistantTextLine("c1-a1", t1.Add(32*time.Second), cwd, "req-c1-1", "claude-sonnet-4-6",
			usageMap(3200, 690, 2100, 0),
			"Added `--json` output to `cmd/status.go`:\n\n```go\nif jsonOutput {\n\treturn json.NewEncoder(os.Stdout).Encode(report)\n}\n```\n\nAll existing table tests still pass."),
	}
	if err := writeJSONL(filepath.Join(dir, cliSessionID+".jsonl"), lines1, t1); err != nil {
		return err
	}

	t2 := now.AddDate(0, 0, -24)
	lines2 := []sampleLine{
		userLine("c2-u1", t2, cwd, "Scaffold the cobra root command and config loader."),
		assistantTextLine("c2-a1", t2.Add(50*time.Second), cwd, "req-c2-1", "claude-haiku-4-5",
			usageMap(1900, 520, 800, 0),
			"Initialized `cmd/root.go` with `--config` flag support and XDG config directory lookup."),
	}
	return writeJSONL(filepath.Join(dir, cliSession2ID+".jsonl"), lines2, t2)
}

func seedDatabase(database *store.Store, now time.Time) error {
	if err := database.SetSettings(map[string]string{
		"notify_mac": "false",
	}); err != nil {
		return err
	}

	history := []store.ApprovalHistoryEntry{
		{
			ProjectID:    weatherProjectID,
			ProjectName:  "weather-pulse",
			SessionID:    weatherSessionID,
			ToolName:     "Edit",
			InputSummary: "Forecast.tsx",
			Outcome:      "allowed_always",
			AnsweredBy:   "computer",
			AskedAt:      now.Add(-12 * time.Minute),
			AnsweredAt:   now.Add(-11*time.Minute - 52*time.Second),
		},
		{
			ProjectID:    portfolioProjectID,
			ProjectName:  "portfolio-site",
			SessionID:    portfolioSessionID,
			ToolName:     "Bash",
			InputSummary: "npm run build",
			Outcome:      "allowed",
			AnsweredBy:   "iPhone",
			AskedAt:      now.Add(-26 * time.Hour),
			AnsweredAt:   now.Add(-26*time.Hour + 14*time.Second),
		},
		{
			ProjectID:    cliProjectID,
			ProjectName:  "gitsnap-cli",
			SessionID:    cliSessionID,
			ToolName:     "Bash",
			InputSummary: "rm -rf dist/",
			Outcome:      "denied",
			AnsweredBy:   "iPhone",
			AskedAt:      now.Add(-52 * time.Hour),
			AnsweredAt:   now.Add(-52*time.Hour + 9*time.Second),
		},
		{
			ProjectID:    cliProjectID,
			ProjectName:  "gitsnap-cli",
			SessionID:    cliSessionID,
			ToolName:     "Bash",
			InputSummary: "go test ./...",
			Outcome:      "allowed",
			AnsweredBy:   "iPhone",
			AskedAt:      now.Add(-7 * 24 * time.Hour),
			AnsweredAt:   now.Add(-7*24*time.Hour + 6*time.Second),
		},
	}
	for _, entry := range history {
		if err := database.RecordApprovalHistory(entry); err != nil {
			return err
		}
	}

	prompts := []struct {
		title string
		body  string
	}{
		{"Run tests & fix failures", "Run the test suite and fix any failing assertions without changing public APIs."},
		{"Review uncommitted diff", "Inspect the current git diff for edge cases, missing error handling, and style issues."},
		{"Summarize recent changes", "Summarize what changed in this repository over the last few commits in bullet points."},
	}
	for _, prompt := range prompts {
		if _, err := database.CreatePrompt(prompt.title, prompt.body, now); err != nil {
			return err
		}
	}
	return nil
}

func pendingPermissionInput(sessionsRoot string) hooks.Input {
	suggestions := []json.RawMessage{
		json.RawMessage(`{"type":"addRules","rules":[{"toolName":"Bash","ruleContent":"npm test:*"}],"behavior":"allow","destination":"localSettings"}`),
	}
	return hooks.Input{
		SessionID:             weatherSessionID,
		TranscriptPath:        filepath.Join(sessionsRoot, weatherProjectID, weatherSessionID+".jsonl"),
		Cwd:                   "/Users/demo/Developer/weather-pulse",
		Event:                 "PermissionRequest",
		ToolName:              "Bash",
		ToolInput:             json.RawMessage(`{"command":"npm test -- --run","description":"Run unit tests for the 5-day forecast component"}`),
		PermissionSuggestions: suggestions,
	}
}

// The sample chats are short; scaled up, the usage screen looks like a real month of work.
const demoTokenScale = 60

func usageMap(input, output, cacheRead, cacheWrite int64) map[string]any {
	return map[string]any{
		"input_tokens":                input * demoTokenScale,
		"output_tokens":               output * demoTokenScale,
		"cache_read_input_tokens":     cacheRead * demoTokenScale,
		"cache_creation_input_tokens": cacheWrite * demoTokenScale,
	}
}

func userLine(uuid string, ts time.Time, cwd, text string) sampleLine {
	msg, _ := json.Marshal(map[string]any{"role": "user", "content": text})
	return sampleLine{
		Type:       "user",
		UUID:       uuid,
		Timestamp:  ts.UTC().Format(time.RFC3339),
		Cwd:        cwd,
		Entrypoint: "claude-vscode",
		Message:    msg,
	}
}

func assistantTextLine(uuid string, ts time.Time, cwd, reqID, model string, usage map[string]any, text string) sampleLine {
	msg, _ := json.Marshal(map[string]any{
		"id":      "msg-" + uuid,
		"role":    "assistant",
		"model":   model,
		"usage":   usage,
		"content": []map[string]any{{"type": "text", "text": text}},
	})
	return sampleLine{
		Type:       "assistant",
		UUID:       uuid,
		Timestamp:  ts.UTC().Format(time.RFC3339),
		RequestID:  reqID,
		Cwd:        cwd,
		Entrypoint: "claude-vscode",
		Message:    msg,
	}
}

func assistantToolUseLine(uuid string, ts time.Time, cwd, reqID, model string, usage map[string]any, toolID, name string, input map[string]any) sampleLine {
	msg, _ := json.Marshal(map[string]any{
		"id":    "msg-" + uuid,
		"role":  "assistant",
		"model": model,
		"usage": usage,
		"content": []map[string]any{
			{"type": "tool_use", "id": toolID, "name": name, "input": input},
		},
	})
	return sampleLine{
		Type:       "assistant",
		UUID:       uuid,
		Timestamp:  ts.UTC().Format(time.RFC3339),
		RequestID:  reqID,
		Cwd:        cwd,
		Entrypoint: "claude-vscode",
		Message:    msg,
	}
}

func toolResultLine(uuid string, ts time.Time, cwd, toolUseID, text string, extra map[string]any) sampleLine {
	msg, _ := json.Marshal(map[string]any{
		"role": "user",
		"content": []map[string]any{
			{"type": "tool_result", "tool_use_id": toolUseID, "content": text},
		},
	})
	var rawExtra json.RawMessage
	if extra != nil {
		rawExtra, _ = json.Marshal(extra)
	}
	return sampleLine{
		Type:          "user",
		UUID:          uuid,
		Timestamp:     ts.UTC().Format(time.RFC3339),
		Cwd:           cwd,
		Entrypoint:    "claude-vscode",
		Message:       msg,
		ToolUseResult: rawExtra,
	}
}

func writeJSONL(path string, lines []sampleLine, modTime time.Time) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	for _, line := range lines {
		encoded, err := json.Marshal(line)
		if err != nil {
			file.Close()
			return err
		}
		if _, err := file.Write(append(encoded, '\n')); err != nil {
			file.Close()
			return err
		}
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Chtimes(path, modTime, modTime)
}

func appendJSONL(path string, lines []sampleLine) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	for _, line := range lines {
		encoded, err := json.Marshal(line)
		if err != nil {
			return err
		}
		if _, err := file.Write(append(encoded, '\n')); err != nil {
			return err
		}
	}
	return nil
}
