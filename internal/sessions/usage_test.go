package sessions

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ducorin/internal/store"
)

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestPriceUsage(t *testing.T) {
	tests := []struct {
		name      string
		model     string
		speed     string
		input     int64
		output    int64
		cacheRead int64
		cache5m   int64
		cache1h   int64
		wantCost  float64
		wantOk    bool
	}{
		{
			name:      "fable-5-2 with 5m and 1h cache writes",
			model:     "claude-fable-5-2",
			input:     1_000_000,
			output:    500_000,
			cacheRead: 2_000_000,
			cache5m:   1_000_000, // 1.25 * 8 = 10
			cache1h:   1_000_000, // 2.0 * 8 = 16
			wantCost:  8.0 + 20.0 + 0.40 + 10.0 + 16.0,
			wantOk:    true,
		},
		{
			name:      "fable-5-1",
			model:     "claude-fable-5-1",
			input:     1_000_000,
			output:    1_000_000,
			cacheRead: 1_000_000,
			wantCost:  10.0 + 50.0 + 0.25,
			wantOk:    true,
		},
		{
			name:      "fable-5",
			model:     "claude-fable-5",
			input:     1_000_000,
			output:    1_000_000,
			cacheRead: 1_000_000,
			wantCost:  10.0 + 50.0 + 1.00,
			wantOk:    true,
		},
		{
			name:      "opus-5-5 normal vs fast",
			model:     "claude-opus-5-5-20260501",
			speed:     "fast",
			input:     1_000_000,
			output:    1_000_000,
			cacheRead: 1_000_000,
			cache5m:   1_000_000, // 1.25 * 8 = 10
			wantCost:  8.0 + 40.0 + 0.40 + 10.0,
			wantOk:    true,
		},
		{
			name:      "opus-5 fast",
			model:     "claude-opus-5",
			speed:     "fast",
			input:     1_000_000,
			output:    1_000_000,
			cacheRead: 1_000_000,
			wantCost:  10.0 + 50.0 + 1.00,
			wantOk:    true,
		},
		{
			name:      "opus-4-6",
			model:     "claude-opus-4-6",
			input:     1_000_000,
			output:    1_000_000,
			cacheRead: 1_000_000,
			wantCost:  5.0 + 25.0 + 0.50,
			wantOk:    true,
		},
		{
			name:      "sonnet-5-5 and date suffix",
			model:     "claude-sonnet-5-5-20260601",
			input:     1_000_000,
			output:    1_000_000,
			cacheRead: 1_000_000,
			wantCost:  2.0 + 10.0 + 0.10,
			wantOk:    true,
		},
		{
			name:      "sonnet-4-6",
			model:     "claude-sonnet-4-6",
			input:     1_000_000,
			output:    1_000_000,
			cacheRead: 1_000_000,
			wantCost:  3.0 + 15.0 + 0.30,
			wantOk:    true,
		},
		{
			name:      "haiku-4-5",
			model:     "claude-haiku-4-5-20251001",
			input:     1_000_000,
			output:    1_000_000,
			cacheRead: 1_000_000,
			wantCost:  1.0 + 5.0 + 0.10,
			wantOk:    true,
		},
		{
			name:      "haiku-5-5 under threshold",
			model:     "claude-haiku-5-5",
			input:     50_000,
			output:    100_000,
			cacheRead: 50_000, // 50k + 50k = 100k <= 100000
			wantCost:  0.005 + 0.05 + 0.0005,
			wantOk:    true,
		},
		{
			name:      "haiku-5-5 over threshold",
			model:     "claude-haiku-5-5",
			input:     50_001,
			output:    100_000,
			cacheRead: 50_000, // 100001 > 100000
			wantCost:  (50_001*0.50 + 100_000*2.50 + 50_000*0.05) / 1_000_000,
			wantOk:    true,
		},
		{
			name:   "unknown model is unpriced",
			model:  "claude-future-9-9",
			input:  1_000_000,
			output: 1_000_000,
			wantOk: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := PriceUsage(tc.model, tc.speed, tc.input, tc.output, tc.cacheRead, tc.cache5m, tc.cache1h)
			if ok != tc.wantOk {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOk)
			}
			if !almostEqual(got, tc.wantCost) {
				t.Fatalf("cost = %.10f, want %.10f", got, tc.wantCost)
			}
		})
	}
}

func TestUsageAnalyticsDeduplicationAndSubagents(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, "-Users-me-demo")
	subagentDir := filepath.Join(projectDir, "sess-1", "subagents")
	if err := os.MkdirAll(subagentDir, 0o755); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 16, 14, 0, 0, 0, time.Local)
	tsToday := now.Format(time.RFC3339)

	// Main session: repeated message.id+requestId (streaming partial then final) + synthetic line + unknown model.
	mainJSONL := "" +
		`{"type":"assistant","timestamp":"` + tsToday + `","requestId":"req-1","cwd":"/Users/me/demo","message":{"id":"msg-1","model":"claude-sonnet-4-6","usage":{"input_tokens":1000,"output_tokens":10,"cache_read_input_tokens":0}}}` + "\n" +
		`{"type":"assistant","timestamp":"` + tsToday + `","requestId":"req-1","cwd":"/Users/me/demo","message":{"id":"msg-1","model":"claude-sonnet-4-6","usage":{"input_tokens":1000,"output_tokens":200,"cache_read_input_tokens":0}}}` + "\n" +
		`{"type":"assistant","timestamp":"` + tsToday + `","requestId":"req-syn","message":{"id":"msg-syn","model":"<synthetic>","usage":{"input_tokens":9999,"output_tokens":9999}}}` + "\n" +
		`{"type":"assistant","timestamp":"` + tsToday + `","requestId":"req-unk","message":{"id":"msg-unk","model":"claude-mystery-1","usage":{"input_tokens":500,"output_tokens":100}}}` + "\n"

	if err := os.WriteFile(filepath.Join(projectDir, "sess-1.jsonl"), []byte(mainJSONL), 0o600); err != nil {
		t.Fatal(err)
	}

	// Resumed session repeats msg-1/req-1: must be counted once.
	if err := os.WriteFile(filepath.Join(projectDir, "sess-2.jsonl"), []byte(
		`{"type":"assistant","timestamp":"`+tsToday+`","requestId":"req-1","message":{"id":"msg-1","model":"claude-sonnet-4-6","usage":{"input_tokens":1000,"output_tokens":200,"cache_read_input_tokens":0}}}`+"\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}

	// Subagent transcript in subfolder.
	if err := os.WriteFile(filepath.Join(subagentDir, "agent-1.jsonl"), []byte(
		`{"type":"assistant","timestamp":"`+tsToday+`","requestId":"req-sub","message":{"id":"msg-sub","model":"claude-haiku-4-5","usage":{"input_tokens":2000,"output_tokens":500}}}`+"\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}

	library := NewLibrary(root)
	analytics, err := library.UsageAnalytics(now)
	if err != nil {
		t.Fatal(err)
	}

	// msg-1 (1000 in, 200 out) + msg-sub (2000 in, 500 out) + msg-unk (500 in, 100 out)
	if analytics.Today.InputTokens != 3500 {
		t.Fatalf("Today.InputTokens = %d, want 3500", analytics.Today.InputTokens)
	}
	if analytics.Today.OutputTokens != 800 {
		t.Fatalf("Today.OutputTokens = %d, want 800", analytics.Today.OutputTokens)
	}
	if analytics.Today.UnpricedTokens != 600 {
		t.Fatalf("Today.UnpricedTokens = %d, want 600", analytics.Today.UnpricedTokens)
	}
	wantCost := (1000*3.0+200*15.0)/1_000_000 + (2000*1.0+500*5.0)/1_000_000
	if !almostEqual(analytics.Today.CostUSD, wantCost) {
		t.Fatalf("Today.CostUSD = %.10f, want %.10f", analytics.Today.CostUSD, wantCost)
	}
	if len(analytics.Projects) != 1 || analytics.Projects[0].Name != "demo" {
		t.Fatalf("unexpected projects: %+v", analytics.Projects)
	}
	if len(analytics.Daily) != 30 {
		t.Fatalf("Daily len = %d, want 30", len(analytics.Daily))
	}
}

func TestUsageHistorySurvivesFileDeletionAndRescan(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, "-Users-me-demo")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 16, 14, 0, 0, 0, time.Local)
	tsToday := now.Format(time.RFC3339)
	transcript := filepath.Join(projectDir, "sess-1.jsonl")
	content := "" +
		`{"type":"assistant","timestamp":"` + tsToday + `","requestId":"req-1","cwd":"/Users/me/demo","message":{"id":"msg-1","model":"claude-sonnet-4-6","usage":{"input_tokens":1000,"output_tokens":200,"cache_read_input_tokens":0}}}` + "\n"
	if err := os.WriteFile(transcript, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	library := NewLibrary(root)
	library.SetStore(database)

	first, err := library.UsageAnalytics(now)
	if err != nil {
		t.Fatal(err)
	}
	wantCost := (1000*3.0 + 200*15.0) / 1_000_000
	if first.AllTime.TotalTokens != 1200 || !almostEqual(first.AllTime.CostUSD, wantCost) {
		t.Fatalf("first scan = %+v", first.AllTime)
	}

	// Re-scan with file still present: must not double count.
	rescan, err := library.UsageAnalytics(now)
	if err != nil {
		t.Fatal(err)
	}
	if rescan.AllTime.TotalTokens != 1200 || !almostEqual(rescan.AllTime.CostUSD, wantCost) {
		t.Fatalf("rescan = %+v, want no double count", rescan.AllTime)
	}

	// Delete the transcript file and re-scan: totals must remain unchanged.
	if err := os.Remove(transcript); err != nil {
		t.Fatal(err)
	}
	afterDelete, err := library.UsageAnalytics(now)
	if err != nil {
		t.Fatal(err)
	}
	if afterDelete.AllTime.TotalTokens != 1200 || !almostEqual(afterDelete.AllTime.CostUSD, wantCost) {
		t.Fatalf("after delete = %+v, want unchanged totals", afterDelete.AllTime)
	}
	if len(afterDelete.Projects) != 1 || afterDelete.Projects[0].Name != "demo" {
		t.Fatalf("projects after delete = %+v", afterDelete.Projects)
	}

	// A fresh Library (e.g. after restart) with the same file restored or another file must not double count.
	if err := os.WriteFile(transcript, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	freshLibrary := NewLibrary(root)
	freshLibrary.SetStore(database)
	afterRestart, err := freshLibrary.UsageAnalytics(now)
	if err != nil {
		t.Fatal(err)
	}
	if afterRestart.AllTime.TotalTokens != 1200 || !almostEqual(afterRestart.AllTime.CostUSD, wantCost) {
		t.Fatalf("after restart rescan = %+v, want no double count", afterRestart.AllTime)
	}
}

func TestHiddenFoldersExcludedFromProjectsAndUsage(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 16, 14, 0, 0, 0, time.Local)
	ts := now.Format(time.RFC3339)

	writeProject := func(id, cwd, msgID string, tokens int64) {
		dir := filepath.Join(root, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		line := `{"type":"user","timestamp":"` + ts + `","cwd":"` + cwd + `","message":{"role":"user","content":"hi"}}` + "\n" +
			`{"type":"assistant","timestamp":"` + ts + `","requestId":"req-` + msgID + `","cwd":"` + cwd + `","message":{"id":"` + msgID + `","model":"claude-haiku-4-5","usage":{"input_tokens":` +
			func() string {
				if tokens == 1000 {
					return "1000"
				}
				return "2000"
			}() + `,"output_tokens":0}}}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "sess.jsonl"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeProject("-Users-me-visible", "/Users/me/visible", "1", 1000)
	writeProject("-Users-me-secret", "/Users/me/secret", "2", 2000)
	writeProject("-Users-me-work-sub", "/Users/me/work/sub", "3", 2000)

	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	library := NewLibrary(root)
	library.SetStore(database)
	library.SetHiddenFolders([]string{"secret", "/Users/me/work"})

	projects, err := library.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].Name != "visible" {
		t.Fatalf("ListProjects = %+v, want only visible", projects)
	}

	analytics, err := library.UsageAnalytics(now)
	if err != nil {
		t.Fatal(err)
	}
	if analytics.AllTime.TotalTokens != 1000 {
		t.Fatalf("AllTime.TotalTokens = %d, want 1000", analytics.AllTime.TotalTokens)
	}
	if len(analytics.Projects) != 1 || analytics.Projects[0].Name != "visible" {
		t.Fatalf("UsageAnalytics.Projects = %+v, want only visible", analytics.Projects)
	}
}
