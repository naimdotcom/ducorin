package claude

import (
	"encoding/json"
	"testing"
	"time"

	"ducorin/internal/agent"
)

func TestParsePlanLimits(t *testing.T) {
	raw := []byte(`{
		"subscription_type": "pro",
		"rate_limits_available": true,
		"rate_limits": {
			"five_hour": {"utilization": 41, "resets_at": "2026-12-16T19:40:00+00:00"},
			"seven_day": {"utilization": 22, "resets_at": "2026-12-21T02:00:00+00:00"}
		}
	}`)
	var limits agent.PlanLimits
	if err := json.Unmarshal(raw, &limits); err != nil {
		t.Fatal(err)
	}
	if limits.SubscriptionType != "pro" || !limits.RateLimitsAvailable {
		t.Fatalf("unexpected limits header: %+v", limits)
	}
	if limits.RateLimits.FiveHour == nil || limits.RateLimits.FiveHour.Utilization != 41 {
		t.Fatalf("unexpected five_hour: %+v", limits.RateLimits.FiveHour)
	}
	if limits.RateLimits.SevenDay == nil || limits.RateLimits.SevenDay.Utilization != 22 || limits.RateLimits.SevenDay.ResetsAt != "2026-12-21T02:00:00+00:00" {
		t.Fatalf("unexpected seven_day: %+v", limits.RateLimits.SevenDay)
	}
}

func TestUsageLimitsShowLastValueWhileRefreshing(t *testing.T) {
	fixture := newFixture(t, insideRoot)
	first, err := fixture.runner.UsageLimits()
	if err != nil || first.SubscriptionType != "max" {
		t.Fatalf("first call: %+v, %v", first, err)
	}
	stale := time.Now().Add(-time.Hour)
	fixture.runner.usageMutex.Lock()
	fixture.runner.usageCache = &cachedUsage{limits: agent.PlanLimits{SubscriptionType: "pro"}, at: stale}
	fixture.runner.usageMutex.Unlock()

	shown, err := fixture.runner.UsageLimits()
	if err != nil || shown.SubscriptionType != "pro" {
		t.Fatalf("got %+v, %v; want the last value at once", shown, err)
	}
	eventually(t, "the refreshed limits", func() bool {
		fixture.runner.usageMutex.Lock()
		defer fixture.runner.usageMutex.Unlock()
		return fixture.runner.usageCache.limits.SubscriptionType == "max" && fixture.runner.usageCache.at.After(stale)
	})
}
