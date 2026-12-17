package runner

import (
	"errors"

	"tether/internal/hooks"
)

var (
	ErrQueueEmpty        = errors.New("there are no queued messages")
	ErrQueueItemNotFound = errors.New("queued message not found")
)

type queuedMessage struct {
	id      string
	message Message
}

type sessionQueue struct {
	paused bool
	items  []queuedMessage
}

func (q *sessionQueue) snapshot() hooks.QueueState {
	if q == nil || len(q.items) == 0 {
		return hooks.QueueState{}
	}
	items := make([]hooks.QueueItem, len(q.items))
	for i, item := range q.items {
		items[i] = hooks.QueueItem{
			ID:         item.id,
			Text:       item.message.Text,
			ImageCount: len(item.message.Images),
		}
	}
	return hooks.QueueState{
		Paused: q.paused,
		Items:  items,
	}
}

func (runner *Runner) enqueueLocked(key string, message Message) {
	q := runner.queues[key]
	if q == nil {
		q = &sessionQueue{}
		runner.queues[key] = q
	}
	q.items = append(q.items, queuedMessage{
		id:      randomID(),
		message: message,
	})
}

func (runner *Runner) queueSnapshotLocked(key string) hooks.QueueState {
	return runner.queues[key].snapshot()
}

// RemoveQueued deletes a single item from the session's in-memory queue.
func (runner *Runner) RemoveQueued(project, session, itemID string) error {
	key := project + "/" + session
	runner.mutex.Lock()
	q := runner.queues[key]
	if q == nil {
		runner.mutex.Unlock()
		return ErrQueueItemNotFound
	}
	found := false
	for i, item := range q.items {
		if item.id == itemID {
			q.items = append(q.items[:i], q.items[i+1:]...)
			found = true
			break
		}
	}
	if !found {
		runner.mutex.Unlock()
		return ErrQueueItemNotFound
	}
	if len(q.items) == 0 {
		delete(runner.queues, key)
	}
	snapshot := runner.queueSnapshotLocked(key)
	runner.mutex.Unlock()

	runner.attention.SetQueue(project, session, snapshot)
	return nil
}

// ClearQueue drops all queued messages for a session.
func (runner *Runner) ClearQueue(project, session string) {
	key := project + "/" + session
	runner.mutex.Lock()
	delete(runner.queues, key)
	runner.mutex.Unlock()

	runner.attention.SetQueue(project, session, hooks.QueueState{})
}

// SendNext sends the first queued message for a session and resumes automatic queue progression.
func (runner *Runner) SendNext(project, session string) error {
	if err := runner.setup(); err != nil {
		return err
	}
	runner.Adopt(project, session)
	key := project + "/" + session
	runner.mutex.Lock()
	q := runner.queues[key]
	if q == nil || len(q.items) == 0 {
		runner.mutex.Unlock()
		return ErrQueueEmpty
	}
	proc := runner.processes[key]
	if proc != nil && proc.current() == stateStopping {
		runner.mutex.Unlock()
		return ErrStopping
	}
	if proc != nil && proc.current() == stateWorking {
		q.paused = false
		snapshot := q.snapshot()
		runner.mutex.Unlock()
		runner.attention.SetQueue(project, session, snapshot)
		return nil
	}
	var started bool
	if proc == nil {
		var err error
		proc, err = runner.start(project, session, false, runner.runs[key])
		if err != nil {
			runner.mutex.Unlock()
			return err
		}
		runner.processes[key] = proc
		started = true
	}
	next := q.items[0]
	q.items = q.items[1:]
	q.paused = false
	if len(q.items) == 0 {
		delete(runner.queues, key)
	}
	snapshot := runner.queueSnapshotLocked(key)
	proc.move(eventTurnStarted)
	runner.mutex.Unlock()

	if started {
		runner.attention.SetTetherProcess(project, session, true)
		go runner.follow(proc, proc.stdout)
	}
	runner.attention.SetQueue(project, session, snapshot)
	return runner.deliverStarted(proc, next.message)
}
