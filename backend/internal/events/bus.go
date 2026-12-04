// Package events is the core's in-process event bus. Services emit events
// after their database transaction commits; the plugin registry subscribes
// and fans them out to plugins. Delivery is asynchronous and in order, on one
// worker goroutine, so a slow plugin never blocks an HTTP request.
package events

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"

	"slate/internal/common"
)

// queueSize is how many events can wait for delivery before new ones are dropped.
const queueSize = 1024

// Bus delivers events to subscribers. A nil *Bus is valid and drops everything,
// so services work unchanged when no bus is wired (tests, plugins off).
type Bus struct {
	mu      sync.RWMutex
	subs    []func(sdk.Event)
	queue   chan sdk.Event
	done    chan struct{}
	closed  bool
	logger  *slog.Logger
	pending atomic.Int64 // queued or being delivered
}

// NewBus starts a bus with its delivery worker.
func NewBus(logger *slog.Logger) *Bus {
	if logger == nil {
		logger = slog.Default()
	}
	b := &Bus{queue: make(chan sdk.Event, queueSize), done: make(chan struct{}), logger: logger}
	go b.run()
	return b
}

// Subscribe adds fn; it receives every event, in order.
func (b *Bus) Subscribe(fn func(sdk.Event)) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs = append(b.subs, fn)
}

// HasSubscribers reports whether anyone listens (services skip work otherwise).
func (b *Bus) HasSubscribers() bool {
	if b == nil {
		return false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subs) > 0
}

// Emit queues an event. Call it only after the change has been committed.
func (b *Bus) Emit(eventType string, workspaceID uuid.UUID, a *common.Actor, data any) {
	if !b.HasSubscribers() {
		return
	}
	e, err := sdk.NewEvent(eventType, workspaceID.String(), data)
	if err != nil {
		b.logger.Error("event encode failed", "type", eventType, "err", err)
		return
	}
	if a != nil && a.UserID != uuid.Nil {
		e.ActorID, e.ActorName = a.UserID.String(), a.Name
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.closed {
		return
	}
	b.pending.Add(1)
	select {
	case b.queue <- e:
	default:
		b.pending.Add(-1)
		b.logger.Warn("event queue full, dropping event", "type", eventType)
	}
}

// Close stops accepting events and waits (up to 5s) for queued ones to be delivered.
func (b *Bus) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	if !b.closed {
		b.closed = true
		close(b.queue)
	}
	b.mu.Unlock()
	select {
	case <-b.done:
	case <-time.After(5 * time.Second):
		b.logger.Warn("event bus: timed out draining queue")
	}
}

func (b *Bus) run() {
	defer close(b.done)
	for e := range b.queue {
		b.mu.RLock()
		subs := make([]func(sdk.Event), len(b.subs))
		copy(subs, b.subs)
		b.mu.RUnlock()
		for _, fn := range subs {
			b.deliver(fn, e)
		}
		b.pending.Add(-1)
	}
}

// Wait blocks until every queued event has been delivered, or timeout passes.
// It reports whether the bus became idle. Tests and graceful checks use it.
func (b *Bus) Wait(timeout time.Duration) bool {
	if b == nil {
		return true
	}
	deadline := time.Now().Add(timeout)
	for b.pending.Load() > 0 {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
	return true
}

func (b *Bus) deliver(fn func(sdk.Event), e sdk.Event) {
	defer func() {
		if r := recover(); r != nil {
			b.logger.Error("event subscriber panicked", "type", e.Type, "panic", r)
		}
	}()
	fn(e)
}
