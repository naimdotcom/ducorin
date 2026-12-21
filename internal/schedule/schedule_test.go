package schedule

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ducorin/internal/agent"
	"ducorin/internal/store"
)

type fakeRunner struct {
	newChats []string
	sent     []string
	sendErr  error
}

func (runner *fakeRunner) NewSession(project string, _ agent.Settings, message agent.Message) (string, error) {
	id := "chat-" + string(rune('a'+len(runner.newChats)))
	runner.newChats = append(runner.newChats, message.Text)
	return id, nil
}

func (runner *fakeRunner) Send(project, session string, message agent.Message) error {
	if runner.sendErr != nil {
		return runner.sendErr
	}
	runner.sent = append(runner.sent, session+":"+message.Text)
	return nil
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	database, err := store.Open(filepath.Join(t.TempDir(), "ducorin.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func TestDueRunsAMissedSlotOnce(t *testing.T) {
	created := time.Date(2026, 12, 20, 7, 0, 0, 0, time.Local)
	schedule := store.Schedule{Cron: "0 8 * * *", Enabled: true, Approved: true, CreatedAt: created}
	if due(schedule, created.Add(30*time.Minute)) {
		t.Fatal("due before 8:00")
	}
	asleepUntil := time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local)
	if !due(schedule, asleepUntil) {
		t.Fatal("missed run not due after waking")
	}
	schedule.LastRunAt = asleepUntil
	if due(schedule, asleepUntil.Add(time.Hour)) {
		t.Fatal("ran again for another missed slot")
	}
	if !due(schedule, time.Date(2026, 12, 24, 8, 0, 0, 0, time.Local)) {
		t.Fatal("not due at the next 8:00")
	}
	schedule.Approved = false
	if due(schedule, time.Date(2026, 12, 25, 8, 0, 0, 0, time.Local)) {
		t.Fatal("unapproved schedule ran")
	}
}

func TestRunsReuseOneChatAndSkipWhileBusy(t *testing.T) {
	database := openStore(t)
	runner := &fakeRunner{}
	scheduler := New(database, runner)
	busy := false
	scheduler.ChatBusy = func(string, string) bool { return busy }
	saved, err := database.AddSchedule(store.Schedule{Project: "p", Name: "News", Cron: "* * * * *", Prompt: "news", Source: store.ScheduleFromApp, Approved: true, Enabled: true, CreatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scheduler.RunNow(saved.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := scheduler.RunNow(saved.ID); err != nil {
		t.Fatal(err)
	}
	if len(runner.newChats) != 1 || len(runner.sent) != 1 || runner.sent[0] != "chat-a:news" {
		t.Fatalf("new chats %v, sent %v; want one chat reused", runner.newChats, runner.sent)
	}
	busy = true
	after, _ := scheduler.RunNow(saved.ID)
	if after.LastResult != resultBusy || len(runner.sent) != 1 {
		t.Fatalf("result %q, sent %v; want a skip while busy", after.LastResult, runner.sent)
	}
	busy = false
	runner.sendErr = errors.New("chat deleted")
	after, _ = scheduler.RunNow(saved.ID)
	if after.ChatID != "chat-b" || after.LastResult != resultRan {
		t.Fatalf("chat %q result %q; want a fresh chat when the old one is gone", after.ChatID, after.LastResult)
	}
}

func TestFileSchedulesWaitForApproval(t *testing.T) {
	database := openStore(t)
	folder := t.TempDir()
	scheduler := New(database, &fakeRunner{})
	scheduler.ProjectFolder = func(string) (string, error) { return folder, nil }
	write := func(content string) {
		os.MkdirAll(filepath.Join(folder, ".ducorin"), 0o755)
		if err := os.WriteFile(filepath.Join(folder, FilePath), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"schedules":[{"name":"News","cron":"0 8 * * *","prompt":"news"},{"name":"Bad","cron":"nope","prompt":"x"}]}`)
	if err := scheduler.SyncFile("p"); err != nil {
		t.Fatal(err)
	}
	list, _ := database.Schedules("p")
	if len(list) != 1 || list[0].Approved || list[0].Source != store.ScheduleFromFile {
		t.Fatalf("got %+v; want one unapproved file schedule (the invalid one skipped)", list)
	}
	if _, err := scheduler.RunNow(list[0].ID); err == nil {
		t.Fatal("an unapproved file schedule ran")
	}
	list[0].Approved = true
	database.UpdateSchedule(list[0])
	if err := scheduler.SyncFile("p"); err != nil {
		t.Fatal(err)
	}
	if list, _ = database.Schedules("p"); !list[0].Approved {
		t.Fatal("unchanged file lost its approval")
	}
	write(`{"schedules":[{"name":"News","cron":"0 9 * * *","prompt":"news"}]}`)
	scheduler.SyncFile("p")
	if list, _ = database.Schedules("p"); list[0].Approved || list[0].Cron != "0 9 * * *" {
		t.Fatalf("changed entry %+v; want new timetable, approval needed again", list[0])
	}
	os.Remove(filepath.Join(folder, FilePath))
	scheduler.SyncFile("p")
	if list, _ = database.Schedules("p"); len(list) != 0 {
		t.Fatalf("schedules left after the file was deleted: %+v", list)
	}
}

func TestBudgetWarnsOnceAndPausesSchedules(t *testing.T) {
	database := openStore(t)
	cost := 5.0
	var sent []string
	budget := NewBudget(database, func() (float64, error) { return cost, nil }, func(title, _ string) { sent = append(sent, title) })
	if budget.OverLimit() {
		t.Fatal("over a limit that isn't set")
	}
	budget.SetLimit(10)
	budget.Check()
	cost = 8.5
	budget.Check()
	budget.Check()
	cost = 12
	budget.Check()
	budget.Check()
	if len(sent) != 2 || !strings.HasPrefix(sent[0], "80%") || !strings.Contains(sent[1], "reached") {
		t.Fatalf("warnings %v; want one at 80%% and one at 100%%", sent)
	}
	runner := &fakeRunner{}
	scheduler := New(database, runner)
	scheduler.Budget = budget
	saved, _ := database.AddSchedule(store.Schedule{Project: "p", Name: "News", Cron: "* * * * *", Prompt: "news", Approved: true, Enabled: true, CreatedAt: time.Now()})
	after, _ := scheduler.RunNow(saved.ID)
	if after.LastResult != resultOverBudget || len(runner.newChats) != 0 {
		t.Fatalf("result %q; want a skip over the limit", after.LastResult)
	}
}

func TestCheckExplainsBadTimetables(t *testing.T) {
	err := Check(store.Schedule{Name: "x", Prompt: "y", Cron: "every day"})
	if err == nil || !strings.Contains(err.Error(), "0 8 * * *") {
		t.Fatalf("err = %v", err)
	}
	if err := Check(store.Schedule{Name: "x", Prompt: "y", Cron: "@daily"}); err != nil {
		t.Fatalf("@daily refused: %v", err)
	}
}
