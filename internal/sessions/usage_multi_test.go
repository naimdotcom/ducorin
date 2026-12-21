package sessions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ducorin/internal/store"
)

func TestParseCodexUsageFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout-test.jsonl")
	lines := []string{
		`{"timestamp":"2026-12-20T10:00:00Z","type":"turn_context","payload":{"cwd":"/Users/me/app","model":"gpt-5-codex"}}`,
		`{"timestamp":"2026-12-20T10:00:05Z","type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":1000,"cached_input_tokens":600,"cache_write_input_tokens":50,"output_tokens":200}},"rate_limits":{"plan_type":"plus","primary":{"used_percent":25.0,"window_minutes":300,"resets_at":1800000000}}}}`,
		`{"timestamp":"2026-12-20T10:01:00Z","type":"event_msg","payload":{"type":"token_count","info":null,"rate_limits":{"plan_type":"plus","primary":{"used_percent":30.0,"window_minutes":300,"resets_at":1800000000}}}}`,
	}
	var content string
	for _, line := range lines {
		content += line + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	parsed, limits := parseCodexUsageFile(path, "2026/12/20/rollout-test.jsonl", time.Now())
	if len(parsed.events) != 1 {
		t.Fatalf("got %d events, want 1", len(parsed.events))
	}
	ev := parsed.events[0]
	if ev.Agent != "codex" {
		t.Fatalf("agent = %q, want codex", ev.Agent)
	}
	if ev.Model != "gpt-5-codex" {
		t.Fatalf("model = %q, want gpt-5-codex", ev.Model)
	}
	if ev.InputTokens != 400 {
		t.Fatalf("uncached InputTokens = %d, want 400", ev.InputTokens)
	}
	if ev.CacheReadTokens != 600 || ev.CacheWriteTokens != 50 || ev.OutputTokens != 200 {
		t.Fatalf("unexpected token breakdown: %+v", ev)
	}
	if ev.ProjectName != "app" {
		t.Fatalf("projectName = %q, want app", ev.ProjectName)
	}
	if limits == nil || limits.PlanType != "plus" || limits.Primary == nil || limits.Primary.UsedPercent != 30.0 {
		t.Fatalf("unexpected rate limits: %+v", limits)
	}
}

func TestMultiAgentUsageFilteringAndOpenRouterCache(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	db, err := store.Open(filepath.Join(t.TempDir(), "ducorin.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/model/openai/gpt-5-codex":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"id": "openai/gpt-5-codex",
					"pricing": map[string]string{
						"prompt":           "0.000002",
						"completion":       "0.000010",
						"input_cache_read": "0.0000005",
					},
				},
			})
		case "/models":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{
						"id":      "openrouter/auto",
						"pricing": map[string]string{"prompt": "-1", "completion": "-1"},
					},
					{
						"id":      "google/gemini-2.5-pro",
						"pricing": map[string]string{"prompt": "0.00000125", "completion": "0.00001"},
					},
					{
						"id":      "unused/model-ignored",
						"pricing": map[string]string{"prompt": "0.000099", "completion": "0.000099"},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	lib := NewLibrary(t.TempDir())
	lib.SetStore(db)
	saved, err := lib.syncWantedPrices(context.Background(), server.URL, map[string]string{
		"gpt-5-codex":     "codex",
		"gemini-2-5-pro":  "antigravity",
		"openrouter/auto": "other",
	}, now)
	if err != nil {
		t.Fatalf("syncWantedPrices: %v", err)
	}
	if saved != 2 {
		t.Fatalf("saved = %d, want 2 (skipping -1 router and unused model)", saved)
	}

	prices, err := db.ModelPrices()
	if err != nil {
		t.Fatal(err)
	}
	priceMap := map[string]store.ModelPrice{}
	for _, p := range prices {
		priceMap[p.ModelKey] = p
	}
	if _, ok := priceMap["model-ignored"]; ok {
		t.Fatalf("unused model should not be cached")
	}

	events := []store.UsageEvent{
		{DedupKey: "c1", Agent: "claude", ProjectID: "p1", ProjectName: "Ducorin", Timestamp: now, Model: "claude-sonnet-4-6", InputTokens: 1_000_000, OutputTokens: 0},
		{DedupKey: "x1", Agent: "codex", ProjectID: "p1", ProjectName: "Ducorin", Timestamp: now, Model: "gpt-5-codex", InputTokens: 1_000_000, OutputTokens: 1_000_000},
		{DedupKey: "a1", Agent: "antigravity", ProjectID: "p2", ProjectName: "Docs", Timestamp: now, Model: "mystery-internal-model", InputTokens: 500_000, OutputTokens: 100_000},
	}

	all := buildUsageAnalyticsFor(events, priceMap, now, "", UsageAllTime)
	if len(all.Agents) != 3 {
		t.Fatalf("got %d agents, want 3", len(all.Agents))
	}
	// Claude: $3 + Codex: ($2 + $10) = $15
	if !almostEqual(all.AllTime.CostUSD, 15.0) {
		t.Fatalf("all cost = %f, want 15.0", all.AllTime.CostUSD)
	}
	if all.AllTime.UnpricedTokens != 600_000 {
		t.Fatalf("unpriced tokens = %d, want 600000", all.AllTime.UnpricedTokens)
	}
	if len(all.Projects[0].Agents) != 2 {
		t.Fatalf("expected Ducorin project to list 2 agents, got %v", all.Projects[0].Agents)
	}

	codexOnly := buildUsageAnalyticsFor(events, priceMap, now, "codex", UsageAllTime)
	if !almostEqual(codexOnly.AllTime.CostUSD, 12.0) {
		t.Fatalf("codex cost = %f, want 12.0", codexOnly.AllTime.CostUSD)
	}
	if len(codexOnly.Agents) != 3 {
		t.Fatalf("Agents summary should still include all 3 agents when filtered, got %d", len(codexOnly.Agents))
	}
	if len(codexOnly.Models) != 1 || codexOnly.Models[0].Agent != "codex" {
		t.Fatalf("unexpected codex models: %+v", codexOnly.Models)
	}
}

func TestAgentListAddsUpToThePeriodTotal(t *testing.T) {
	now := time.Date(2026, 12, 21, 15, 0, 0, 0, time.Local)
	events := []store.UsageEvent{
		{DedupKey: "today", Agent: "claude", ProjectID: "p1", Timestamp: now.Add(-time.Hour), Model: "claude-sonnet-4-6", InputTokens: 1_000_000},
		{DedupKey: "week", Agent: "codex", ProjectID: "p1", Timestamp: now.AddDate(0, 0, -3), Model: "claude-sonnet-4-6", InputTokens: 1_000_000},
		{DedupKey: "month", Agent: "claude", ProjectID: "p2", Timestamp: now.AddDate(0, 0, -20), Model: "claude-sonnet-4-6", InputTokens: 1_000_000},
		{DedupKey: "old", Agent: "claude", ProjectID: "p3", Timestamp: now.AddDate(0, 0, -60), Model: "claude-sonnet-4-6", InputTokens: 1_000_000},
	}
	periods := map[UsagePeriod]float64{UsageToday: 3, UsageLast7Days: 6, UsageLast30Days: 9, UsageAllTime: 12}
	for period, want := range periods {
		analytics := buildUsageAnalyticsFor(events, nil, now, "", period)
		var agents, models, projects float64
		for _, each := range analytics.Agents {
			agents += each.CostUSD
		}
		for _, each := range analytics.Models {
			models += each.CostUSD
		}
		for _, each := range analytics.Projects {
			projects += each.CostUSD
		}
		if !almostEqual(agents, want) || !almostEqual(models, want) || !almostEqual(projects, want) {
			t.Errorf("%s: agents %.2f, models %.2f, projects %.2f, want %.2f each", period, agents, models, projects, want)
		}
	}
	if month := buildUsageAnalyticsFor(events, nil, now, "", UsageLast30Days); !almostEqual(month.Last30Days.CostUSD, 9) || !almostEqual(month.AllTime.CostUSD, 12) {
		t.Errorf("period totals changed: 30 days %.2f, all time %.2f", month.Last30Days.CostUSD, month.AllTime.CostUSD)
	}
}

func TestDisplayNamesMatchPublicPrices(t *testing.T) {
	if got := canonicalPriceKey("Gemini Helium"); got != canonicalPriceKey("google/gemini-helium") {
		t.Errorf("Gemini Helium became %q, which doesn't match google/gemini-helium", got)
	}
	if got := guessOpenRouterIDs("antigravity", canonicalPriceKey("Gemini Helium")); len(got) == 0 || got[0] != "google/gemini-helium" {
		t.Errorf("guessed %v, want google/gemini-helium first", got)
	}
}

func TestPublicPriceComesFirst(t *testing.T) {
	cached := map[string]store.ModelPrice{"claude-sonnet-4-6": {InputPerM: 1, OutputPerM: 1}}
	if cost, _ := priceWithCache(cached, "claude-sonnet-4-6", "", 1_000_000, 0, 0, 0, 0); !almostEqual(cost, 1) {
		t.Errorf("cost = %.2f, want the fetched $1, not the built-in $3", cost)
	}
	if cost, _ := priceWithCache(nil, "claude-sonnet-4-6", "", 1_000_000, 0, 0, 0, 0); !almostEqual(cost, 3) {
		t.Errorf("offline cost = %.2f, want the built-in $3", cost)
	}
}
