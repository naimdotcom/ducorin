package claude

import (
	"encoding/json"
	"testing"
	"tether/internal/agent"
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
