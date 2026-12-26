package agent

import (
	"context"
	"sync"
)

// Event is one message of the answer stream. docs/api.md lists the names.
type Event struct {
	Name string
	Data any
}

// Turn is a running or finished answer. It keeps its events, so a client that lost
// the connection can read the whole answer again.
type Turn struct {
	mu      sync.Mutex
	events  []Event
	done    bool
	changed chan struct{}
	stop    context.CancelCauseFunc
}

func newTurn() *Turn { return &Turn{changed: make(chan struct{})} }

func (t *Turn) emit(name string, data any) { t.update(false, Event{name, data}) }

// finish adds the last events and ends every reader.
func (t *Turn) finish(events ...Event) { t.update(true, events...) }

func (t *Turn) update(done bool, events ...Event) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = append(t.events, events...)
	t.done = t.done || done
	close(t.changed)
	t.changed = make(chan struct{})
}

// Read passes every event to write, from the first one, until the turn ends, the
// reader leaves or write fails. The turn itself keeps running in the last two cases.
func (t *Turn) Read(ctx context.Context, write func(Event) error) error {
	next := 0
	for {
		t.mu.Lock()
		pending, done, changed := t.events[next:], t.done, t.changed
		t.mu.Unlock()
		for _, event := range pending {
			if err := write(event); err != nil {
				return err
			}
		}
		next += len(pending)
		if done {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}
