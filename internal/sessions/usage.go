package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tether/internal/store"
)

type cachedUsageFile struct {
	size    int64
	modTime time.Time
	cwd     string
	events  []store.UsageEvent
}

type usageRecord struct {
	Timestamp string        `json:"timestamp"`
	RequestID string        `json:"requestId"`
	Cwd       string        `json:"cwd"`
	Message   *usageMessage `json:"message"`
}

type usageMessage struct {
	ID    string      `json:"id"`
	Model string      `json:"model"`
	Usage *tokenUsage `json:"usage"`
}

type tokenUsage struct {
	InputTokens              int64          `json:"input_tokens"`
	OutputTokens             int64          `json:"output_tokens"`
	CacheReadInputTokens     int64          `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64          `json:"cache_creation_input_tokens"`
	CacheCreation            *cacheCreation `json:"cache_creation"`
	Speed                    string         `json:"speed"`
}

type cacheCreation struct {
	Ephemeral5mInputTokens int64 `json:"ephemeral_5m_input_tokens"`
	Ephemeral1hInputTokens int64 `json:"ephemeral_1h_input_tokens"`
}

// UsageTotals summarizes token counts and API-price estimate USD for a time window.
type UsageTotals struct {
	InputTokens      int64   `json:"inputTokens"`
	OutputTokens     int64   `json:"outputTokens"`
	CacheReadTokens  int64   `json:"cacheReadTokens"`
	CacheWriteTokens int64   `json:"cacheWriteTokens"`
	TotalTokens      int64   `json:"totalTokens"`
	CostUSD          float64 `json:"costUsd"`
	UnpricedTokens   int64   `json:"unpricedTokens"`
}

// DailyUsage is one calendar day (Mac local time) in the 30-day chart.
type DailyUsage struct {
	Date             string  `json:"date"`
	InputTokens      int64   `json:"inputTokens"`
	OutputTokens     int64   `json:"outputTokens"`
	CacheReadTokens  int64   `json:"cacheReadTokens"`
	CacheWriteTokens int64   `json:"cacheWriteTokens"`
	TotalTokens      int64   `json:"totalTokens"`
	CostUSD          float64 `json:"costUsd"`
}

// ModelUsage summarizes usage for a single model.
type ModelUsage struct {
	Model            string  `json:"model"`
	Priced           bool    `json:"priced"`
	InputTokens      int64   `json:"inputTokens"`
	OutputTokens     int64   `json:"outputTokens"`
	CacheReadTokens  int64   `json:"cacheReadTokens"`
	CacheWriteTokens int64   `json:"cacheWriteTokens"`
	TotalTokens      int64   `json:"totalTokens"`
	CostUSD          float64 `json:"costUsd"`
}

// ProjectUsage summarizes usage for a single project.
type ProjectUsage struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	InputTokens      int64   `json:"inputTokens"`
	OutputTokens     int64   `json:"outputTokens"`
	CacheReadTokens  int64   `json:"cacheReadTokens"`
	CacheWriteTokens int64   `json:"cacheWriteTokens"`
	TotalTokens      int64   `json:"totalTokens"`
	CostUSD          float64 `json:"costUsd"`
}

// UsageAnalytics holds de-duplicated transcript cost and token analytics.
type UsageAnalytics struct {
	Today      UsageTotals    `json:"today"`
	Last7Days  UsageTotals    `json:"last7Days"`
	Last30Days UsageTotals    `json:"last30Days"`
	AllTime    UsageTotals    `json:"allTime"`
	Daily      []DailyUsage   `json:"daily"`
	Models     []ModelUsage   `json:"models"`
	Projects   []ProjectUsage `json:"projects"`
}

type modelPrice struct {
	input     float64
	output    float64
	cacheRead float64
}

var baseModelPrices = map[string]modelPrice{
	"claude-fable-5-2":  {input: 8, output: 40, cacheRead: 0.20},
	"claude-fable-5-1":  {input: 10, output: 50, cacheRead: 0.25},
	"claude-fable-5":    {input: 10, output: 50, cacheRead: 1.00},
	"claude-opus-5-5":   {input: 4, output: 20, cacheRead: 0.20},
	"claude-opus-5":     {input: 5, output: 25, cacheRead: 0.50},
	"claude-opus-4-8":   {input: 5, output: 25, cacheRead: 0.50},
	"claude-opus-4-7":   {input: 5, output: 25, cacheRead: 0.50},
	"claude-opus-4-6":   {input: 5, output: 25, cacheRead: 0.50},
	"claude-sonnet-5-5": {input: 2, output: 10, cacheRead: 0.10},
	"claude-sonnet-5":   {input: 2, output: 10, cacheRead: 0.20},
	"claude-sonnet-4-6": {input: 3, output: 15, cacheRead: 0.30},
	"claude-haiku-4-5":  {input: 1, output: 5, cacheRead: 0.10},
}

// normalizeModelID strips a trailing -YYYYMMDD date suffix if present.
func normalizeModelID(model string) string {
	if len(model) > 9 && model[len(model)-9] == '-' {
		suffix := model[len(model)-8:]
		allDigits := true
		for i := 0; i < len(suffix); i++ {
			if suffix[i] < '0' || suffix[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return model[:len(model)-9]
		}
	}
	return model
}

// PriceUsage computes the API list price in USD for one usage event.
// Unknown models return (0, false) and are never guessed.
func PriceUsage(model, speed string, input, output, cacheRead, cache5m, cache1h int64) (float64, bool) {
	base := normalizeModelID(model)
	var price modelPrice
	if base == "claude-haiku-5-5" {
		if input+cacheRead+cache5m+cache1h <= 100_000 {
			price = modelPrice{input: 0.10, output: 0.50, cacheRead: 0.01}
		} else {
			price = modelPrice{input: 0.50, output: 2.50, cacheRead: 0.05}
		}
	} else {
		var ok bool
		price, ok = baseModelPrices[base]
		if !ok {
			return 0, false
		}
		if speed == "fast" {
			switch base {
			case "claude-opus-5-5":
				price = modelPrice{input: 8, output: 40, cacheRead: 0.40}
			case "claude-opus-5":
				price = modelPrice{input: 10, output: 50, cacheRead: 1.00}
			}
		}
	}
	cost := (float64(input)*price.input +
		float64(output)*price.output +
		float64(cacheRead)*price.cacheRead +
		float64(cache5m)*price.input*1.25 +
		float64(cache1h)*price.input*2.0) / 1_000_000
	return cost, true
}

// UsageAnalytics scans all transcript files (including subagent transcripts) under the library root,
// de-duplicates repeated message/request entries, persists changed files to the store, and aggregates
// token and cost analytics from the stored history.
func (library *Library) UsageAnalytics(now time.Time) (UsageAnalytics, error) {
	var collected []store.UsageEvent
	projectCwds := map[string]string{}

	err := filepath.WalkDir(library.root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() || !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			return nil
		}
		rel, err := filepath.Rel(library.root, path)
		if err != nil {
			return nil
		}
		projectID, _, found := strings.Cut(filepath.ToSlash(rel), "/")
		if !found || !isSafeName(projectID) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		cached, changed := library.cachedFileUsage(path, rel, projectID, info)
		if cached.cwd != "" && projectCwds[projectID] == "" {
			projectCwds[projectID] = cached.cwd
		}
		if library.store == nil || changed {
			collected = append(collected, cached.events...)
		}
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return UsageAnalytics{}, err
	}

	deduped := dedupUsageEvents(collected)
	if len(deduped) > 0 {
		projectNames := map[string]string{}
		for i := range deduped {
			projectID := deduped[i].ProjectID
			name, ok := projectNames[projectID]
			if !ok {
				name = projectID
				if cwd := projectCwds[projectID]; cwd != "" {
					name = filepath.Base(cwd)
				} else if path, err := library.ProjectPath(projectID); err == nil && path != "" {
					name = filepath.Base(path)
				}
				projectNames[projectID] = name
			}
			deduped[i].ProjectName = name
		}
	}

	if library.store != nil {
		if err := library.store.UpsertUsageEvents(deduped); err != nil {
			return UsageAnalytics{}, err
		}
		stored, err := library.store.UsageEvents()
		if err != nil {
			return UsageAnalytics{}, err
		}
		return buildUsageAnalytics(library.filterHiddenUsageEvents(stored, projectCwds), now), nil
	}
	return buildUsageAnalytics(library.filterHiddenUsageEvents(deduped, projectCwds), now), nil
}

func (library *Library) filterHiddenUsageEvents(events []store.UsageEvent, projectCwds map[string]string) []store.UsageEvent {
	if len(library.hiddenFolders) == 0 || len(events) == 0 {
		return events
	}
	hiddenIDs := map[string]bool{}
	checked := map[string]bool{}
	for _, event := range events {
		if checked[event.ProjectID] {
			continue
		}
		checked[event.ProjectID] = true
		path := projectCwds[event.ProjectID]
		if path == "" {
			if resolved, err := library.ProjectPath(event.ProjectID); err == nil {
				path = resolved
			}
		}
		name := event.ProjectName
		if path != "" {
			name = filepath.Base(path)
		} else if name == "" {
			name = event.ProjectID
		}
		if library.isHiddenFolder(path, name) {
			hiddenIDs[event.ProjectID] = true
		}
	}
	if len(hiddenIDs) == 0 {
		return events
	}
	filtered := make([]store.UsageEvent, 0, len(events))
	for _, event := range events {
		if !hiddenIDs[event.ProjectID] {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

func dedupUsageEvents(events []store.UsageEvent) []store.UsageEvent {
	deduped := make([]store.UsageEvent, 0, len(events))
	seen := make(map[string]int, len(events))
	for _, event := range events {
		if event.DedupKey == "" {
			deduped = append(deduped, event)
			continue
		}
		if idx, exists := seen[event.DedupKey]; exists {
			if event.TotalTokens() > deduped[idx].TotalTokens() {
				deduped[idx] = event
			}
			continue
		}
		seen[event.DedupKey] = len(deduped)
		deduped = append(deduped, event)
	}
	return deduped
}

func buildUsageAnalytics(events []store.UsageEvent, now time.Time) UsageAnalytics {
	localNow := now.In(time.Local)
	todayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, localNow.Location())
	last7Start := todayStart.AddDate(0, 0, -6)
	last30Start := todayStart.AddDate(0, 0, -29)

	daily := make([]DailyUsage, 30)
	dailyIndex := make(map[string]int, 30)
	for i := 0; i < 30; i++ {
		date := last30Start.AddDate(0, 0, i).Format("2006-01-02")
		daily[i] = DailyUsage{Date: date}
		dailyIndex[date] = i
	}

	analytics := UsageAnalytics{
		Daily:    daily,
		Models:   []ModelUsage{},
		Projects: []ProjectUsage{},
	}
	modelMap := map[string]*ModelUsage{}
	projectMap := map[string]*ProjectUsage{}

	for _, event := range events {
		cost, priced := PriceUsage(event.Model, event.Speed, event.InputTokens, event.OutputTokens, event.CacheReadTokens, event.Cache5mTokens, event.Cache1hTokens)
		tokens := event.TotalTokens()
		localTime := event.Timestamp.In(localNow.Location())

		addToTotals(&analytics.AllTime, event, cost, priced)
		if !localTime.Before(last30Start) {
			addToTotals(&analytics.Last30Days, event, cost, priced)
		}
		if !localTime.Before(last7Start) {
			addToTotals(&analytics.Last7Days, event, cost, priced)
		}
		if !localTime.Before(todayStart) {
			addToTotals(&analytics.Today, event, cost, priced)
		}

		dateKey := localTime.Format("2006-01-02")
		if idx, ok := dailyIndex[dateKey]; ok {
			analytics.Daily[idx].InputTokens += event.InputTokens
			analytics.Daily[idx].OutputTokens += event.OutputTokens
			analytics.Daily[idx].CacheReadTokens += event.CacheReadTokens
			analytics.Daily[idx].CacheWriteTokens += event.CacheWriteTokens
			analytics.Daily[idx].TotalTokens += tokens
			analytics.Daily[idx].CostUSD += cost
		}

		modelKey := normalizeModelID(event.Model)
		modelEntry, ok := modelMap[modelKey]
		if !ok {
			modelEntry = &ModelUsage{Model: modelKey, Priced: priced}
			modelMap[modelKey] = modelEntry
		}
		modelEntry.InputTokens += event.InputTokens
		modelEntry.OutputTokens += event.OutputTokens
		modelEntry.CacheReadTokens += event.CacheReadTokens
		modelEntry.CacheWriteTokens += event.CacheWriteTokens
		modelEntry.TotalTokens += tokens
		modelEntry.CostUSD += cost

		projEntry, ok := projectMap[event.ProjectID]
		if !ok {
			name := event.ProjectName
			if name == "" {
				name = event.ProjectID
			}
			projEntry = &ProjectUsage{ID: event.ProjectID, Name: name}
			projectMap[event.ProjectID] = projEntry
		} else if projEntry.Name == projEntry.ID && event.ProjectName != "" && event.ProjectName != event.ProjectID {
			projEntry.Name = event.ProjectName
		}
		projEntry.InputTokens += event.InputTokens
		projEntry.OutputTokens += event.OutputTokens
		projEntry.CacheReadTokens += event.CacheReadTokens
		projEntry.CacheWriteTokens += event.CacheWriteTokens
		projEntry.TotalTokens += tokens
		projEntry.CostUSD += cost
	}

	for _, entry := range modelMap {
		analytics.Models = append(analytics.Models, *entry)
	}
	sort.Slice(analytics.Models, func(a, b int) bool {
		if analytics.Models[a].CostUSD != analytics.Models[b].CostUSD {
			return analytics.Models[a].CostUSD > analytics.Models[b].CostUSD
		}
		if analytics.Models[a].TotalTokens != analytics.Models[b].TotalTokens {
			return analytics.Models[a].TotalTokens > analytics.Models[b].TotalTokens
		}
		return analytics.Models[a].Model < analytics.Models[b].Model
	})

	for _, entry := range projectMap {
		analytics.Projects = append(analytics.Projects, *entry)
	}
	sort.Slice(analytics.Projects, func(a, b int) bool {
		if analytics.Projects[a].CostUSD != analytics.Projects[b].CostUSD {
			return analytics.Projects[a].CostUSD > analytics.Projects[b].CostUSD
		}
		if analytics.Projects[a].TotalTokens != analytics.Projects[b].TotalTokens {
			return analytics.Projects[a].TotalTokens > analytics.Projects[b].TotalTokens
		}
		return analytics.Projects[a].ID < analytics.Projects[b].ID
	})

	return analytics
}

func addToTotals(totals *UsageTotals, event store.UsageEvent, cost float64, priced bool) {
	tokens := event.TotalTokens()
	totals.InputTokens += event.InputTokens
	totals.OutputTokens += event.OutputTokens
	totals.CacheReadTokens += event.CacheReadTokens
	totals.CacheWriteTokens += event.CacheWriteTokens
	totals.TotalTokens += tokens
	totals.CostUSD += cost
	if !priced {
		totals.UnpricedTokens += tokens
	}
}

func (library *Library) cachedFileUsage(path, rel, projectID string, info fs.FileInfo) (cachedUsageFile, bool) {
	library.mutex.Lock()
	if library.usageCache == nil {
		library.usageCache = map[string]cachedUsageFile{}
	}
	cached, ok := library.usageCache[path]
	library.mutex.Unlock()
	if ok && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) {
		return cached, false
	}
	parsed := parseUsageFile(path, rel, projectID, info.ModTime())
	parsed.size = info.Size()
	parsed.modTime = info.ModTime()
	stored := parsed
	if library.store != nil {
		stored.events = nil
	}
	library.mutex.Lock()
	library.usageCache[path] = stored
	library.mutex.Unlock()
	return parsed, true
}

func parseUsageFile(path, rel, projectID string, fallbackTime time.Time) cachedUsageFile {
	file, err := os.Open(path)
	if err != nil {
		return cachedUsageFile{}
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 256*1024)
	var result cachedUsageFile
	lineNum := 0
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			lineNum++
			hasCwd := result.cwd == "" && bytes.Contains(line, []byte(`"cwd"`))
			hasUsage := bytes.Contains(line, []byte(`"usage"`))
			if hasCwd || hasUsage {
				var entry usageRecord
				if json.Unmarshal(line, &entry) == nil {
					if result.cwd == "" && entry.Cwd != "" {
						result.cwd = entry.Cwd
					}
					if hasUsage && entry.Message != nil && entry.Message.Usage != nil {
						model := entry.Message.Model
						if model != "" && model != "<synthetic>" {
							ts := parseTimestamp(entry.Timestamp, fallbackTime)
							u := entry.Message.Usage
							var cache5m, cache1h int64
							if u.CacheCreation != nil && (u.CacheCreation.Ephemeral5mInputTokens > 0 || u.CacheCreation.Ephemeral1hInputTokens > 0) {
								cache5m = u.CacheCreation.Ephemeral5mInputTokens
								cache1h = u.CacheCreation.Ephemeral1hInputTokens
							} else if u.CacheCreationInputTokens > 0 {
								cache5m = u.CacheCreationInputTokens
							}
							cacheWrite := cache5m + cache1h
							if u.CacheCreationInputTokens > cacheWrite {
								cacheWrite = u.CacheCreationInputTokens
							}
							dedupKey := makeDedupKey(entry.Message.ID, entry.RequestID)
							if dedupKey == "" {
								dedupKey = fmt.Sprintf("f:%s#%d", filepath.ToSlash(rel), lineNum)
							}
							result.events = append(result.events, store.UsageEvent{
								DedupKey:         dedupKey,
								ProjectID:        projectID,
								Timestamp:        ts,
								Model:            model,
								Speed:            u.Speed,
								InputTokens:      u.InputTokens,
								OutputTokens:     u.OutputTokens,
								CacheReadTokens:  u.CacheReadInputTokens,
								Cache5mTokens:    cache5m,
								Cache1hTokens:    cache1h,
								CacheWriteTokens: cacheWrite,
							})
						}
					}
				}
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return result
			}
			break
		}
	}
	return result
}

func makeDedupKey(messageID, requestID string) string {
	switch {
	case messageID != "" && requestID != "":
		return "m:" + messageID + "|r:" + requestID
	case messageID != "":
		return "m:" + messageID
	case requestID != "":
		return "r:" + requestID
	default:
		return ""
	}
}

func parseTimestamp(raw string, fallback time.Time) time.Time {
	if raw == "" {
		return fallback
	}
	if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return ts
	}
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts
	}
	return fallback
}
