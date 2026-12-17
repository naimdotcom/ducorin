package server

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"tether/internal/runner"
	"tether/internal/sessions"
)

type usageAPI struct {
	library *sessions.Library
	runner  *runner.Runner
}

func (api *usageAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/usage", api.handleUsage)
}

type usageResponse struct {
	PlanLimits     *runner.PlanLimits `json:"planLimits,omitempty"`
	LimitsError    string             `json:"limitsError,omitempty"`
	PlanMonthlyUSD float64            `json:"planMonthlyUsd,omitempty"`
	sessions.UsageAnalytics
}

func (api *usageAPI) handleUsage(writer http.ResponseWriter, request *http.Request) {
	var (
		analytics    sessions.UsageAnalytics
		analyticsErr error
		limits       runner.PlanLimits
		limitsErr    error
		group        sync.WaitGroup
	)
	group.Add(2)
	go func() {
		defer group.Done()
		analytics, analyticsErr = api.library.UsageAnalytics(time.Now())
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
	if limitsErr != nil {
		response.LimitsError = limitsErr.Error()
	} else {
		response.PlanLimits = &limits
		if strings.EqualFold(limits.SubscriptionType, "pro") {
			response.PlanMonthlyUSD = 20
		}
	}
	writeJSON(writer, request, response)
}
