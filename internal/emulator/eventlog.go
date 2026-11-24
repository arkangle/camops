package emulator

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Reply is one VISCA reply sent back to the client.
type Reply struct {
	Hex  string `json:"hex"`
	Desc string `json:"desc"`
}

// Event records one request received by the emulator and what it did.
type Event struct {
	ID      uint64    `json:"id"`
	Time    time.Time `json:"time"`
	Remote  string    `json:"remote"`
	Framing string    `json:"framing"`
	Seq     *uint32   `json:"seq,omitempty"`
	Payload string    `json:"payload,omitempty"` // IP payload type
	Request string    `json:"request"`           // hex
	Decoded string    `json:"decoded"`
	Replies []Reply   `json:"replies"`
	Error   string    `json:"error,omitempty"`
	Ignored bool      `json:"ignored,omitempty"`
}

// EventLog keeps the most recent events, writes each to a slog.Logger and
// fans them out to subscribers.
type EventLog struct {
	mu     sync.Mutex
	max    int
	nextID uint64
	events []Event
	subs   map[chan Event]struct{}
	logger *slog.Logger
}

// NewEventLog returns a log keeping up to max events. logger may be nil.
func NewEventLog(max int, logger *slog.Logger) *EventLog {
	return &EventLog{max: max, subs: map[chan Event]struct{}{}, logger: logger}
}

// Add records e, assigning its ID.
func (l *EventLog) Add(e Event) {
	l.mu.Lock()
	l.nextID++
	e.ID = l.nextID
	l.events = append(l.events, e)
	if len(l.events) > l.max {
		l.events = append(l.events[:0:0], l.events[len(l.events)-l.max:]...)
	}
	for ch := range l.subs {
		select {
		case ch <- e:
		default: // slow subscriber: drop
		}
	}
	l.mu.Unlock()

	if l.logger != nil {
		l.logEvent(e)
	}
}

func (l *EventLog) logEvent(e Event) {
	attrs := []any{"remote", e.Remote, "framing", e.Framing}
	if e.Seq != nil {
		attrs = append(attrs, "seq", *e.Seq)
	}
	attrs = append(attrs, "req", e.Request, "cmd", e.Decoded)
	if len(e.Replies) > 0 {
		descs := make([]string, len(e.Replies))
		for i, r := range e.Replies {
			descs[i] = r.Desc
		}
		attrs = append(attrs, "reply", strings.Join(descs, ", "))
	}
	level := slog.LevelInfo
	msg := "request"
	if e.Ignored {
		msg = "ignored"
	}
	if e.Error != "" {
		level = slog.LevelWarn
		attrs = append(attrs, "error", e.Error)
	}
	l.logger.Log(context.Background(), level, msg, attrs...)
}

// Subscribe returns the current backlog and a channel of new events. Call
// cancel when done.
func (l *EventLog) Subscribe() (backlog []Event, ch <-chan Event, cancel func()) {
	c := make(chan Event, 256)
	l.mu.Lock()
	backlog = append([]Event(nil), l.events...)
	l.subs[c] = struct{}{}
	l.mu.Unlock()
	return backlog, c, func() {
		l.mu.Lock()
		delete(l.subs, c)
		l.mu.Unlock()
	}
}
