package schedule

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"ducorin/internal/store"
)

const (
	// SettingDailyLimit is the daily cost limit in US dollars; empty or 0 means no limit.
	SettingDailyLimit = "daily_cost_limit_usd"
	// settingDailyAlerted remembers the last warning sent ("2026-12-21 80"), so each one goes out once a day.
	settingDailyAlerted = "daily_cost_alerted"
	warnAtShare         = 0.8
)

// Budget compares today's estimated cost with the daily limit. The cost is an estimate at public API
// prices, so reaching the limit warns and pauses schedules but never stops a chat someone started.
type Budget struct {
	store     *store.Store
	todayCost func() (float64, error)
	notify    func(title, body string)
	now       func() time.Time
}

func NewBudget(database *store.Store, todayCost func() (float64, error), notify func(title, body string)) *Budget {
	return &Budget{store: database, todayCost: todayCost, notify: notify, now: time.Now}
}

// Limit is the daily limit in dollars; 0 means none.
func (budget *Budget) Limit() float64 {
	value, _, err := budget.store.Setting(SettingDailyLimit)
	if err != nil {
		return 0
	}
	limit, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || limit < 0 {
		return 0
	}
	return limit
}

func (budget *Budget) SetLimit(limit float64) error {
	value := ""
	if limit > 0 {
		value = strconv.FormatFloat(limit, 'f', 2, 64)
	}
	return budget.store.SetSettings(map[string]string{SettingDailyLimit: value})
}

// OverLimit reports whether today's estimate has reached the limit.
func (budget *Budget) OverLimit() bool {
	limit := budget.Limit()
	if limit <= 0 {
		return false
	}
	cost, err := budget.todayCost()
	return err == nil && cost >= limit
}

// Check sends one warning at 80% of the limit and one at 100%, at most once each per day.
func (budget *Budget) Check() {
	limit := budget.Limit()
	if limit <= 0 {
		return
	}
	cost, err := budget.todayCost()
	if err != nil {
		log.Printf("daily cost limit: %v", err)
		return
	}
	level := 0
	switch {
	case cost >= limit:
		level = 100
	case cost >= limit*warnAtShare:
		level = 80
	default:
		return
	}
	today := budget.now().Format("2006-01-02")
	sent, _, _ := budget.store.Setting(settingDailyAlerted)
	if sentDay, sentLevel, ok := strings.Cut(sent, " "); ok && sentDay == today {
		if previous, _ := strconv.Atoi(sentLevel); previous >= level {
			return
		}
	}
	if err := budget.store.SetSettings(map[string]string{settingDailyAlerted: fmt.Sprintf("%s %d", today, level)}); err != nil {
		log.Printf("daily cost limit: %v", err)
		return
	}
	if level == 100 {
		budget.notify("Daily cost limit reached",
			fmt.Sprintf("About $%.2f today, over your $%.2f limit. Scheduled runs are paused until midnight; your own chats keep working.", cost, limit))
		return
	}
	budget.notify("80% of today's cost limit",
		fmt.Sprintf("About $%.2f of your $%.2f daily limit is used.", cost, limit))
}
