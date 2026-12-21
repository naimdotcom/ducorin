// Package schedule runs agents on a timetable: "every weekday at 8:00, ask Claude for the news".
package schedule

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/robfig/cron/v3"

	"ducorin/internal/agent"
	"ducorin/internal/store"
)

// Runner starts and continues chats; agent.Router is the real one.
type Runner interface {
	NewSession(project string, settings agent.Settings, message agent.Message) (string, error)
	Send(project, session string, message agent.Message) error
}

// Scheduler checks the schedules once a minute and starts the ones that are due.
type Scheduler struct {
	store  *store.Store
	runner Runner
	// ChatBusy reports whether a chat is still working, so a run never piles onto the last one.
	ChatBusy func(project, session string) bool
	// Budget, when set, skips runs once today's estimated cost reaches the daily limit.
	Budget *Budget
	// ProjectFolder and Projects find each project's .ducorin/schedules.json.
	ProjectFolder func(project string) (string, error)
	Projects      func() ([]string, error)

	now   func() time.Time
	mutex sync.Mutex
}

func New(database *store.Store, runner Runner) *Scheduler {
	return &Scheduler{store: database, runner: runner, now: time.Now}
}

const (
	maxNameRunes   = 80
	maxPromptRunes = 20_000
)

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// NextRun is when a schedule runs next after the given time, in this computer's time zone.
func NextRun(spec string, after time.Time) (time.Time, error) {
	parsed, err := cronParser.Parse(strings.TrimSpace(spec))
	if err != nil {
		return time.Time{}, fmt.Errorf("%q isn't a valid timetable. Use five fields: minute hour day month weekday, such as \"0 8 * * *\" for every day at 8:00", spec)
	}
	return parsed.Next(after), nil
}

// Check returns a sentence for the person when a schedule can't be saved as it is.
func Check(schedule store.Schedule) error {
	switch {
	case strings.TrimSpace(schedule.Name) == "":
		return errors.New("Give the schedule a name")
	case utf8.RuneCountInString(schedule.Name) > maxNameRunes:
		return fmt.Errorf("Keep the name under %d characters", maxNameRunes)
	case strings.TrimSpace(schedule.Prompt) == "":
		return errors.New("Write what the agent should do")
	case utf8.RuneCountInString(schedule.Prompt) > maxPromptRunes:
		return fmt.Errorf("Keep the prompt under %d characters", maxPromptRunes)
	}
	_, err := NextRun(schedule.Cron, time.Now())
	return err
}

// due is when a schedule should have run last: the first slot after its previous run (or creation).
// A slot missed while the computer slept is run once on wake, never once per missed slot.
func due(schedule store.Schedule, now time.Time) bool {
	if !schedule.Enabled || !schedule.Approved {
		return false
	}
	since := schedule.LastRunAt
	if since.IsZero() {
		since = schedule.CreatedAt
	}
	next, err := NextRun(schedule.Cron, since)
	return err == nil && !next.After(now)
}

// Start checks the schedules until ctx ends. Cron's smallest step is one minute, so it wakes at
// each minute on the wall clock; that also catches up after sleep, when one long timer would fire late.
func (scheduler *Scheduler) Start(ctx context.Context) {
	go func() {
		scheduler.SyncFiles()
		for count := 0; ; count++ {
			now := scheduler.now()
			wait := now.Truncate(time.Minute).Add(time.Minute).Sub(now)
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			if count%5 == 4 {
				scheduler.SyncFiles()
				if scheduler.Budget != nil {
					scheduler.Budget.Check()
				}
			}
			scheduler.Tick()
		}
	}()
}

// Tick runs every schedule that is due now.
func (scheduler *Scheduler) Tick() {
	schedules, err := scheduler.store.Schedules("")
	if err != nil {
		log.Printf("schedules: %v", err)
		return
	}
	now := scheduler.now()
	for _, schedule := range schedules {
		if due(schedule, now) {
			scheduler.run(schedule)
		}
	}
}

// RunNow starts a schedule at once, whatever its timetable says.
func (scheduler *Scheduler) RunNow(id int64) (store.Schedule, error) {
	schedule, err := scheduler.store.Schedule(id)
	if err != nil {
		return store.Schedule{}, err
	}
	if !schedule.Approved {
		return schedule, errors.New("Approve this schedule before running it")
	}
	scheduler.run(schedule)
	return scheduler.store.Schedule(id)
}

// Results shown on a schedule after a run.
const (
	resultRan         = "Ran"
	resultBusy        = "Skipped: the last run was still working"
	resultOverBudget  = "Skipped: today's cost limit was reached"
	resultFailedStart = "Failed: "
)

func (scheduler *Scheduler) run(schedule store.Schedule) {
	scheduler.mutex.Lock()
	defer scheduler.mutex.Unlock()
	now := scheduler.now()
	chatID := schedule.ChatID
	result := resultRan
	reuse := chatID != "" && !schedule.NewChatEachRun
	switch {
	case scheduler.Budget != nil && scheduler.Budget.OverLimit():
		result = resultOverBudget
	case reuse && scheduler.ChatBusy != nil && scheduler.ChatBusy(schedule.Project, chatID):
		result = resultBusy
	default:
		message := agent.Message{Text: schedule.Prompt}
		var err error
		if reuse {
			err = scheduler.runner.Send(schedule.Project, chatID, message)
		}
		if !reuse || err != nil {
			// The chat may have been deleted; a fresh one keeps the schedule working.
			settings := agent.Settings{Agent: schedule.Agent, Model: schedule.Model, Mode: schedule.Mode}
			chatID, err = scheduler.runner.NewSession(schedule.Project, settings, message)
			if err != nil {
				chatID = schedule.ChatID
			}
		}
		if err != nil {
			result = resultFailedStart + err.Error()
		}
	}
	log.Printf("schedule %q in %s: %s", schedule.Name, schedule.Project, result)
	if err := scheduler.store.RecordScheduleRun(schedule.ID, now, result, chatID); err != nil {
		log.Printf("schedule %q: %v", schedule.Name, err)
	}
}
