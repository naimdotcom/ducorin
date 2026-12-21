package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/schedule"
	"ducorin/internal/sessions"
)

type usageAPI struct {
	library *sessions.Library
	runner  agent.Agent
	budget  *schedule.Budget

	syncMu   sync.Mutex
	syncing  bool
	lastSync time.Time
}

func (api *usageAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/usage", api.handleUsage)
	mux.HandleFunc("POST /api/usage/prices/refresh", api.handleRefreshPrices)
	mux.HandleFunc("PUT /api/usage/daily-limit", api.handleSetDailyLimit)
}

type agentPlanLimit struct {
	Agent       string                    `json:"agent"`
	Name        string                    `json:"name"`
	Available   bool                      `json:"available"`
	PlanLimits  *agent.PlanLimits         `json:"planLimits,omitempty"`
	CodexLimits *sessions.CodexRateLimits `json:"codexLimits,omitempty"`
	Error       string                    `json:"error,omitempty"`
}

type usageResponse struct {
	PlanLimits     *agent.PlanLimits `json:"planLimits,omitempty"`
	LimitsError    string            `json:"limitsError,omitempty"`
	PlanMonthlyUSD float64           `json:"planMonthlyUsd,omitempty"`
	AgentLimits    []agentPlanLimit  `json:"agentLimits,omitempty"`
	// DailyLimitUSD is the daily cost limit that pauses scheduled runs; 0 means none.
	DailyLimitUSD float64 `json:"dailyLimitUsd"`
	sessions.UsageAnalytics
}

func (api *usageAPI) triggerBackgroundPriceSync() {
	api.syncMu.Lock()
	if api.syncing || (!api.lastSync.IsZero() && time.Since(api.lastSync) < 15*time.Minute) {
		api.syncMu.Unlock()
		return
	}
	api.syncing = true
	api.lastSync = time.Now()
	api.syncMu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = api.library.SyncModelPrices(ctx, false)
		api.syncMu.Lock()
		api.syncing = false
		api.syncMu.Unlock()
	}()
}

func (api *usageAPI) handleRefreshPrices(writer http.ResponseWriter, request *http.Request) {
	ctx, cancel := context.WithTimeout(request.Context(), 30*time.Second)
	defer cancel()
	updated, err := api.library.SyncModelPrices(ctx, true)
	if err != nil {
		writeMessage(writer, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(writer, request, map[string]int{"updated": updated})
}

func (api *usageAPI) handleUsage(writer http.ResponseWriter, request *http.Request) {
	agentFilter := strings.TrimSpace(strings.ToLower(request.URL.Query().Get("agent")))
	if agentFilter == "all" {
		agentFilter = ""
	}
	api.triggerBackgroundPriceSync()

	var (
		analytics    sessions.UsageAnalytics
		analyticsErr error
		limits       agent.PlanLimits
		limitsErr    error
		group        sync.WaitGroup
	)
	group.Add(2)
	go func() {
		defer group.Done()
		analytics, analyticsErr = api.library.UsageAnalyticsFor(time.Now(), agentFilter, sessions.ParseUsagePeriod(request.URL.Query().Get("period")))
	}()
	go func() {
		defer group.Done()
		limits, limitsErr = api.runner.UsageLimits()
	}()
	group.Wait()

	if analyticsErr != nil {
		writeAPIError(writer, analyticsErr)
		return
	}
	response := usageResponse{UsageAnalytics: analytics}
	if api.budget != nil {
		response.DailyLimitUSD = api.budget.Limit()
	}
	if errors.Is(limitsErr, agent.ErrAgentOff) {
		// Plan limits are Claude Code's; with it off there is nothing to show or report.
	} else if limitsErr != nil {
		response.LimitsError = limitsErr.Error()
		response.AgentLimits = append(response.AgentLimits, agentPlanLimit{
			Agent: "claude",
			Name:  "Claude Code",
			Error: limitsErr.Error(),
		})
	} else {
		response.PlanLimits = &limits
		if strings.EqualFold(limits.SubscriptionType, "pro") {
			response.PlanMonthlyUSD = 20
		}
		response.AgentLimits = append(response.AgentLimits, agentPlanLimit{
			Agent:      "claude",
			Name:       "Claude Code",
			Available:  limits.RateLimitsAvailable,
			PlanLimits: &limits,
		})
	}
	if codexLimits := api.library.CodexRateLimits(); codexLimits != nil {
		response.AgentLimits = append(response.AgentLimits, agentPlanLimit{
			Agent:       "codex",
			Name:        "Codex",
			Available:   codexLimits.Primary != nil || codexLimits.Secondary != nil,
			CodexLimits: codexLimits,
		})
	}
	writeJSON(writer, request, response)
}

// maxDailyLimitUSD only catches typing mistakes; it is not a real spending cap.
const maxDailyLimitUSD = 100_000

func (api *usageAPI) handleSetDailyLimit(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		LimitUSD float64 `json:"limitUsd"`
	}
	if !readJSON(writer, request, &body, 1<<10) {
		return
	}
	if api.budget == nil {
		writeMessage(writer, http.StatusServiceUnavailable, "The daily limit isn't available in this mode.")
		return
	}
	if body.LimitUSD < 0 || body.LimitUSD > maxDailyLimitUSD {
		writeMessage(writer, http.StatusBadRequest, "Enter a limit between $0 and $100,000. Use 0 for no limit.")
		return
	}
	if err := api.budget.SetLimit(body.LimitUSD); err != nil {
		writeAPIError(writer, err)
		return
	}
	writeJSON(writer, request, map[string]float64{"dailyLimitUsd": api.budget.Limit()})
}
