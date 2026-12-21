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
	"strings"
	"time"

	"ducorin/internal/store"
)

// CodexRateLimitWindow is one rate limit bucket extracted from Codex token_count events.
type CodexRateLimitWindow struct {
	UsedPercent   float64   `json:"usedPercent"`
	WindowMinutes int       `json:"windowMinutes"`
	ResetsAt      time.Time `json:"resetsAt,omitempty"`
}

// CodexRateLimits captures the most recent rate limit snapshot reported by Codex.
type CodexRateLimits struct {
	PlanType  string                `json:"planType,omitempty"`
	Primary   *CodexRateLimitWindow `json:"primary,omitempty"`
	Secondary *CodexRateLimitWindow `json:"secondary,omitempty"`
	UpdatedAt time.Time             `json:"updatedAt,omitempty"`
}

type codexRecord struct {
	Timestamp string          `json:"timestamp"`
	Ordinal   int64           `json:"ordinal"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type codexTurnContext struct {
	Cwd   string `json:"cwd"`
	Model string `json:"model"`
}

type codexEventMsg struct {
	Type       string           `json:"type"`
	Info       *codexTokenInfo  `json:"info"`
	RateLimits *codexRateLimits `json:"rate_limits"`
}

type codexTokenInfo struct {
	LastTokenUsage *codexTokenUsage `json:"last_token_usage"`
}

type codexTokenUsage struct {
	InputTokens           int64 `json:"input_tokens"`
	CachedInputTokens     int64 `json:"cached_input_tokens"`
	CacheWriteInputTokens int64 `json:"cache_write_input_tokens"`
	OutputTokens          int64 `json:"output_tokens"`
}

type codexRateLimits struct {
	PlanType  string           `json:"plan_type"`
	Primary   *codexRateWindow `json:"primary"`
	Secondary *codexRateWindow `json:"secondary"`
}

type codexRateWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int     `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

func codexProjectIDFromCwd(cwd string) string {
	if cwd == "" {
		return "codex"
	}
	cleaned := filepath.ToSlash(filepath.Clean(cwd))
	replacer := strings.NewReplacer("/", "-", " ", "-", ":", "-")
	id := replacer.Replace(cleaned)
	if !isSafeName(id) {
		return "codex"
	}
	return id
}

func (library *Library) scanCodexUsage(projectCwds map[string]string) ([]store.UsageEvent, error) {
	if library.codexRoot == "" {
		return nil, nil
	}
	var collected []store.UsageEvent
	var newestLimits *CodexRateLimits

	err := filepath.WalkDir(library.codexRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() || !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			return nil
		}
		rel, err := filepath.Rel(library.codexRoot, path)
		if err != nil {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		cached, limits, changed := library.cachedCodexFileUsage(path, rel, info)
		if cached.cwd != "" {
			pid := codexProjectIDFromCwd(cached.cwd)
			if projectCwds[pid] == "" {
				projectCwds[pid] = cached.cwd
			}
		}
		if limits != nil && (newestLimits == nil || limits.UpdatedAt.After(newestLimits.UpdatedAt)) {
			copyLimits := *limits
			newestLimits = &copyLimits
		}
		if library.store == nil || changed {
			collected = append(collected, cached.events...)
		}
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if newestLimits != nil {
		library.mutex.Lock()
		if library.codexLimits == nil || newestLimits.UpdatedAt.After(library.codexLimits.UpdatedAt) {
			library.codexLimits = newestLimits
		}
		library.mutex.Unlock()
	}
	return collected, nil
}

// CodexRateLimits returns the most recent rate limit snapshot discovered in Codex sessions.
func (library *Library) CodexRateLimits() *CodexRateLimits {
	library.mutex.Lock()
	defer library.mutex.Unlock()
	if library.codexLimits == nil {
		return nil
	}
	copyLimits := *library.codexLimits
	return &copyLimits
}

func (library *Library) cachedCodexFileUsage(path, rel string, info fs.FileInfo) (cachedUsageFile, *CodexRateLimits, bool) {
	library.mutex.Lock()
	if library.usageCache == nil {
		library.usageCache = map[string]cachedUsageFile{}
	}
	cached, ok := library.usageCache[path]
	library.mutex.Unlock()
	if ok && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) {
		return cached, nil, false
	}
	parsed, limits := parseCodexUsageFile(path, rel, info.ModTime())
	parsed.size = info.Size()
	parsed.modTime = info.ModTime()
	stored := parsed
	if library.store != nil {
		stored.events = nil
	}
	library.mutex.Lock()
	library.usageCache[path] = stored
	library.mutex.Unlock()
	return parsed, limits, true
}

func parseCodexUsageFile(path, rel string, fallbackTime time.Time) (cachedUsageFile, *CodexRateLimits) {
	file, err := os.Open(path)
	if err != nil {
		return cachedUsageFile{}, nil
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 256*1024)
	var result cachedUsageFile
	var currentModel, currentCwd string
	var latestLimits *CodexRateLimits
	lineNum := 0
	slashRel := filepath.ToSlash(rel)

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			lineNum++
			isTurnCtx := bytes.Contains(line, []byte(`"turn_context"`))
			isTokenCount := bytes.Contains(line, []byte(`"token_count"`))
			if isTurnCtx || isTokenCount {
				var rec codexRecord
				if json.Unmarshal(line, &rec) == nil {
					if isTurnCtx && rec.Type == "turn_context" {
						var ctx codexTurnContext
						if json.Unmarshal(rec.Payload, &ctx) == nil {
							if ctx.Cwd != "" {
								currentCwd = ctx.Cwd
								if result.cwd == "" {
									result.cwd = ctx.Cwd
								}
							}
							if ctx.Model != "" {
								currentModel = ctx.Model
							}
						}
					} else if isTokenCount && rec.Type == "event_msg" {
						var msg codexEventMsg
						if json.Unmarshal(rec.Payload, &msg) == nil && msg.Type == "token_count" {
							ts := parseTimestamp(rec.Timestamp, fallbackTime)
							if msg.RateLimits != nil && (msg.RateLimits.Primary != nil || msg.RateLimits.Secondary != nil) {
								snapshot := &CodexRateLimits{
									PlanType:  msg.RateLimits.PlanType,
									UpdatedAt: ts,
								}
								if msg.RateLimits.Primary != nil {
									snapshot.Primary = &CodexRateLimitWindow{
										UsedPercent:   msg.RateLimits.Primary.UsedPercent,
										WindowMinutes: msg.RateLimits.Primary.WindowMinutes,
									}
									if msg.RateLimits.Primary.ResetsAt > 0 {
										snapshot.Primary.ResetsAt = time.Unix(msg.RateLimits.Primary.ResetsAt, 0)
									}
								}
								if msg.RateLimits.Secondary != nil {
									snapshot.Secondary = &CodexRateLimitWindow{
										UsedPercent:   msg.RateLimits.Secondary.UsedPercent,
										WindowMinutes: msg.RateLimits.Secondary.WindowMinutes,
									}
									if msg.RateLimits.Secondary.ResetsAt > 0 {
										snapshot.Secondary.ResetsAt = time.Unix(msg.RateLimits.Secondary.ResetsAt, 0)
									}
								}
								latestLimits = snapshot
							}
							if msg.Info != nil && msg.Info.LastTokenUsage != nil {
								u := msg.Info.LastTokenUsage
								totalRaw := u.InputTokens + u.OutputTokens + u.CacheWriteInputTokens
								if totalRaw == 0 {
									continue
								}
								uncachedInput := u.InputTokens - u.CachedInputTokens
								if uncachedInput < 0 {
									uncachedInput = 0
								}
								model := currentModel
								if model == "" {
									model = "codex"
								}
								projectID := codexProjectIDFromCwd(currentCwd)
								projectName := ""
								if currentCwd != "" {
									projectName = filepath.Base(currentCwd)
								}
								dedupKey := fmt.Sprintf("codex:%s#%d", slashRel, lineNum)
								result.events = append(result.events, store.UsageEvent{
									DedupKey:         dedupKey,
									Agent:            "codex",
									ProjectID:        projectID,
									ProjectName:      projectName,
									Timestamp:        ts,
									Model:            model,
									InputTokens:      uncachedInput,
									OutputTokens:     u.OutputTokens,
									CacheReadTokens:  u.CachedInputTokens,
									CacheWriteTokens: u.CacheWriteInputTokens,
								})
							}
						}
					}
				}
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return result, latestLimits
			}
			break
		}
	}
	return result, latestLimits
}

type extraUsageRecord struct {
	Type      string      `json:"type"`
	Agent     string      `json:"agent"`
	Cwd       string      `json:"cwd"`
	Timestamp string      `json:"timestamp"`
	Model     string      `json:"model"`
	UUID      string      `json:"uuid"`
	Usage     *tokenUsage `json:"usage"`
}

func (library *Library) scanExtraRootUsage(projectCwds map[string]string) ([]store.UsageEvent, error) {
	var collected []store.UsageEvent
	for _, root := range library.extraRoots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if errors.Is(walkErr, os.ErrNotExist) {
					return nil
				}
				return walkErr
			}
			if entry.IsDir() || !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".jsonl") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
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
			cached, changed := library.cachedExtraFileUsage(path, rel, projectID, info)
			if cached.cwd != "" && projectCwds[projectID] == "" {
				projectCwds[projectID] = cached.cwd
			}
			if library.store == nil || changed {
				collected = append(collected, cached.events...)
			}
			return nil
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return collected, nil
}

func (library *Library) cachedExtraFileUsage(path, rel, projectID string, info fs.FileInfo) (cachedUsageFile, bool) {
	library.mutex.Lock()
	if library.usageCache == nil {
		library.usageCache = map[string]cachedUsageFile{}
	}
	cached, ok := library.usageCache[path]
	library.mutex.Unlock()
	if ok && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) {
		return cached, false
	}
	parsed := parseExtraUsageFile(path, rel, projectID, info.ModTime())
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

func parseExtraUsageFile(path, rel, projectID string, fallbackTime time.Time) cachedUsageFile {
	file, err := os.Open(path)
	if err != nil {
		return cachedUsageFile{}
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 256*1024)
	var result cachedUsageFile
	var sessionAgent string
	lineNum := 0
	slashRel := filepath.ToSlash(rel)

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			lineNum++
			hasSession := sessionAgent == "" && bytes.Contains(line, []byte(`"agent-session"`))
			hasCwd := result.cwd == "" && bytes.Contains(line, []byte(`"cwd"`))
			hasUsage := bytes.Contains(line, []byte(`"type":"usage"`)) || bytes.Contains(line, []byte(`"type": "usage"`))
			if hasSession || hasCwd || hasUsage {
				var rec extraUsageRecord
				if json.Unmarshal(line, &rec) == nil {
					if result.cwd == "" && rec.Cwd != "" {
						result.cwd = rec.Cwd
					}
					if rec.Type == "agent-session" && rec.Agent != "" {
						sessionAgent = rec.Agent
					}
					if rec.Type == "usage" && rec.Usage != nil {
						agentID := rec.Agent
						if agentID == "" {
							agentID = sessionAgent
						}
						if agentID == "" {
							continue
						}
						model := rec.Model
						if model == "" {
							model = agentID
						}
						u := rec.Usage
						cacheWrite := u.CacheCreationInputTokens
						if u.CacheCreation != nil {
							cw := u.CacheCreation.Ephemeral5mInputTokens + u.CacheCreation.Ephemeral1hInputTokens
							if cw > cacheWrite {
								cacheWrite = cw
							}
						}
						dedupKey := ""
						if rec.UUID != "" {
							dedupKey = fmt.Sprintf("%s:%s", agentID, rec.UUID)
						} else {
							dedupKey = fmt.Sprintf("%s:%s#%d", agentID, slashRel, lineNum)
						}
						result.events = append(result.events, store.UsageEvent{
							DedupKey:         dedupKey,
							Agent:            agentID,
							ProjectID:        projectID,
							Timestamp:        parseTimestamp(rec.Timestamp, fallbackTime),
							Model:            model,
							InputTokens:      u.InputTokens,
							OutputTokens:     u.OutputTokens,
							CacheReadTokens:  u.CacheReadInputTokens,
							CacheWriteTokens: cacheWrite,
						})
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
