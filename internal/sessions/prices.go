package sessions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ducorin/internal/store"
)

const (
	openRouterBaseURL     = "https://openrouter.ai/api/v1"
	modelPriceRefreshAge  = 24 * time.Hour
	modelPriceHTTPTimeout = 10 * time.Second
)

type openRouterModel struct {
	ID      string            `json:"id"`
	Pricing openRouterPricing `json:"pricing"`
}

type openRouterPricing struct {
	Prompt           string `json:"prompt"`
	Completion       string `json:"completion"`
	InputCacheRead   string `json:"input_cache_read"`
	InputCacheWrite  string `json:"input_cache_write"`
	InputCacheWrite1 string `json:"input_cache_write_1h"`
}

// canonicalPriceKey normalizes a model identifier for matching across local logs and OpenRouter IDs.
// It strips vendor prefixes (e.g. "anthropic/"), trailing -YYYYMMDD date suffixes, and converts dots and spaces
// to hyphens: Antigravity records display names such as "Gemini Helium" for google/gemini-helium.
func canonicalPriceKey(model string) string {
	key := strings.TrimSpace(strings.ToLower(model))
	if _, after, ok := strings.Cut(key, "/"); ok {
		key = after
	}
	if idx := strings.IndexByte(key, ':'); idx > 0 {
		key = key[:idx]
	}
	key = normalizeModelID(key)
	key = strings.Join(strings.Fields(strings.NewReplacer(".", "-", "_", "-").Replace(key)), "-")
	return key
}

// guessOpenRouterIDs returns likely author/slug candidates for a single-model lookup.
func guessOpenRouterIDs(agentID, model string) []string {
	norm := normalizeModelID(strings.TrimSpace(strings.ToLower(model)))
	if strings.Contains(norm, "/") {
		return []string{norm}
	}
	dotNorm := strings.ReplaceAll(norm, ".", "-")
	candidates := []string{}
	add := func(author string) {
		candidates = append(candidates, author+"/"+norm)
		if dotNorm != norm {
			candidates = append(candidates, author+"/"+dotNorm)
		}
	}
	switch {
	case strings.HasPrefix(norm, "claude") || agentID == "claude":
		add("anthropic")
	case strings.HasPrefix(norm, "gpt") || strings.HasPrefix(norm, "o1") || strings.HasPrefix(norm, "o3") || strings.HasPrefix(norm, "o4") || strings.Contains(norm, "codex") || agentID == "codex":
		add("openai")
	case strings.HasPrefix(norm, "gemini") || agentID == "antigravity":
		add("google")
	}
	return candidates
}

func parseOpenRouterPrice(entry openRouterModel, modelKey string, now time.Time) (store.ModelPrice, bool) {
	promptPerTok, err := strconv.ParseFloat(strings.TrimSpace(entry.Pricing.Prompt), 64)
	if err != nil || promptPerTok < 0 {
		return store.ModelPrice{}, false
	}
	completionPerTok, err := strconv.ParseFloat(strings.TrimSpace(entry.Pricing.Completion), 64)
	if err != nil || completionPerTok < 0 {
		return store.ModelPrice{}, false
	}
	parseOpt := func(raw string) float64 {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return 0
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || v < 0 {
			return 0
		}
		return v * 1_000_000
	}
	return store.ModelPrice{
		ModelKey:      modelKey,
		OpenRouterID:  entry.ID,
		InputPerM:     promptPerTok * 1_000_000,
		OutputPerM:    completionPerTok * 1_000_000,
		CacheReadPerM: parseOpt(entry.Pricing.InputCacheRead),
		CacheWrite5mM: parseOpt(entry.Pricing.InputCacheWrite),
		CacheWrite1hM: parseOpt(entry.Pricing.InputCacheWrite1),
		Source:        "openrouter",
		UpdatedAt:     now,
	}, true
}

func fetchOpenRouterSingle(ctx context.Context, client *http.Client, baseURL, candidate string) (openRouterModel, bool) {
	url := strings.TrimRight(baseURL, "/") + "/model/" + candidate
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return openRouterModel{}, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return openRouterModel{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return openRouterModel{}, false
	}
	var envelope struct {
		Data openRouterModel `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil || envelope.Data.ID == "" {
		return openRouterModel{}, false
	}
	return envelope.Data, true
}

// streamOpenRouterCatalog streams /api/v1/models token-by-token and returns prices only for wantedKeys.
func streamOpenRouterCatalog(ctx context.Context, client *http.Client, baseURL string, wantedKeys map[string]bool, now time.Time) ([]store.ModelPrice, error) {
	if len(wantedKeys) == 0 {
		return nil, nil
	}
	url := strings.TrimRight(baseURL, "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openrouter models returned %d", resp.StatusCode)
	}

	decoder := json.NewDecoder(resp.Body)
	tok, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("unexpected openrouter response format")
	}

	var matched []store.ModelPrice
	found := map[string]bool{}
	for decoder.More() {
		keyTok, err := decoder.Token()
		if err != nil {
			break
		}
		field, _ := keyTok.(string)
		if field != "data" {
			var skip json.RawMessage
			_ = decoder.Decode(&skip)
			continue
		}
		arrStart, err := decoder.Token()
		if err != nil {
			break
		}
		if delim, ok := arrStart.(json.Delim); !ok || delim != '[' {
			break
		}
		for decoder.More() {
			var entry openRouterModel
			if err := decoder.Decode(&entry); err != nil {
				break
			}
			key := canonicalPriceKey(entry.ID)
			if !wantedKeys[key] || found[key] {
				continue
			}
			// Skip variant suffixes (e.g. ":free", ":extended") when a canonical entry exists.
			if strings.Contains(entry.ID, ":") {
				continue
			}
			if price, ok := parseOpenRouterPrice(entry, key, now); ok {
				matched = append(matched, price)
				found[key] = true
				if len(found) == len(wantedKeys) {
					return matched, nil
				}
			}
		}
	}
	return matched, nil
}

// SyncModelPrices fetches OpenRouter pricing only for models actually seen in usage history
// (trying the compact single-model endpoint first, then streaming /models for any misses)
// and caches the results in SQLite.
func (library *Library) SyncModelPrices(ctx context.Context, force bool) (int, error) {
	if library.store == nil {
		return 0, nil
	}
	events, err := library.store.UsageEvents()
	if err != nil {
		return 0, err
	}
	existingList, err := library.store.ModelPrices()
	if err != nil {
		return 0, err
	}
	existing := make(map[string]store.ModelPrice, len(existingList))
	for _, p := range existingList {
		existing[p.ModelKey] = p
	}

	now := time.Now()
	wanted := map[string]string{} // canonicalKey -> representative agentID
	for _, event := range events {
		if event.Model == "" || event.Model == "<synthetic>" {
			continue
		}
		if hasSpecialPricing(event.Model) {
			continue
		}
		key := canonicalPriceKey(event.Model)
		if key == "" {
			continue
		}
		if cached, ok := existing[key]; ok {
			if cached.Source == "manual" || (!force && now.Sub(cached.UpdatedAt) < modelPriceRefreshAge) {
				continue
			}
		}
		if _, seen := wanted[key]; !seen {
			wanted[key] = event.Agent
		}
	}
	if len(wanted) == 0 {
		return 0, nil
	}

	return library.syncWantedPrices(ctx, openRouterBaseURL, wanted, now)
}

func (library *Library) syncWantedPrices(ctx context.Context, baseURL string, wanted map[string]string, now time.Time) (int, error) {
	client := &http.Client{Timeout: modelPriceHTTPTimeout}
	var toSave []store.ModelPrice
	remaining := map[string]bool{}

	for key, agentID := range wanted {
		found := false
		for _, candidate := range guessOpenRouterIDs(agentID, key) {
			if entry, ok := fetchOpenRouterSingle(ctx, client, baseURL, candidate); ok {
				if price, valid := parseOpenRouterPrice(entry, key, now); valid {
					toSave = append(toSave, price)
					found = true
					break
				}
			}
		}
		if !found {
			remaining[key] = true
		}
	}

	if len(remaining) > 0 {
		streamed, err := streamOpenRouterCatalog(ctx, client, baseURL, remaining, now)
		if err != nil && len(toSave) == 0 {
			return 0, err
		}
		toSave = append(toSave, streamed...)
	}

	if len(toSave) > 0 {
		if err := library.store.UpsertModelPrices(toSave); err != nil {
			return 0, err
		}
	}
	return len(toSave), nil
}

// hasSpecialPricing marks models whose price depends on more than the model name (Haiku 5.5's two
// tiers by prompt size), which a single public price can't express, so the built-in table prices them.
func hasSpecialPricing(model string) bool {
	return normalizeModelID(model) == "claude-haiku-5-5"
}

// priceWithCache prices an event at the public price fetched from OpenRouter, falling back to the
// built-in table when offline. Fast mode and specially priced models always use the built-in rules.
func priceWithCache(cached map[string]store.ModelPrice, model, speed string, input, output, cacheRead, cache5m, cache1h int64) (float64, bool) {
	if speed == "fast" || hasSpecialPricing(model) {
		if cost, ok := PriceUsage(model, speed, input, output, cacheRead, cache5m, cache1h); ok {
			return cost, true
		}
	}
	p, fetched := cached[canonicalPriceKey(model)]
	if !fetched {
		return PriceUsage(model, speed, input, output, cacheRead, cache5m, cache1h)
	}
	cw5 := p.CacheWrite5mM
	if cw5 == 0 && cache5m > 0 {
		cw5 = p.InputPerM * 1.25
	}
	cw1h := p.CacheWrite1hM
	if cw1h == 0 && cache1h > 0 {
		cw1h = p.InputPerM * 2.0
	}
	cost := (float64(input)*p.InputPerM +
		float64(output)*p.OutputPerM +
		float64(cacheRead)*p.CacheReadPerM +
		float64(cache5m)*cw5 +
		float64(cache1h)*cw1h) / 1_000_000
	return cost, true
}
