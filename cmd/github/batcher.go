package main

import (
	"log/slog"
	"sync"
	"time"
)

type batchKey struct {
	source  string
	repo    string
	private bool
}

type pendingBatch struct {
	events []event
	timer  *time.Timer
}

// eventBatcher holds events for a fixed time from the first one for a
// repository, so that a busy repository can't delay announcements indefinitely.
type eventBatcher struct {
	delay   time.Duration
	send    func(isPrivate bool, messages ...string) error
	mu      sync.Mutex
	pending map[batchKey]*pendingBatch
	sending sync.WaitGroup
	// sendMu keeps the lines of a multi-line announcement together.
	sendMu sync.Mutex
}

func newEventBatcher(delay time.Duration, send func(isPrivate bool, messages ...string) error) *eventBatcher {
	return &eventBatcher{
		delay:   delay,
		send:    send,
		pending: make(map[batchKey]*pendingBatch),
	}
}

func (b *eventBatcher) add(key batchKey, e event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p, ok := b.pending[key]; ok {
		p.events = append(p.events, e)
		return
	}
	p := &pendingBatch{events: []event{e}}
	b.pending[key] = p
	b.sending.Add(1)
	p.timer = time.AfterFunc(b.delay, func() { b.flush(key, p) })
}

func (b *eventBatcher) flush(key batchKey, p *pendingBatch) {
	b.mu.Lock()
	if b.pending[key] != p {
		b.mu.Unlock()
		return
	}
	delete(b.pending, key)
	b.mu.Unlock()
	defer b.sending.Done()
	messages := combineEvents(p.events)
	b.sendMu.Lock()
	defer b.sendMu.Unlock()
	if err := b.send(key.private, messages...); err != nil {
		slog.Error("Unable to send messages", slog.String("repo", key.repo), slog.Any("error", err))
	}
}

// flushAll announces everything still held and waits for it to be sent.
func (b *eventBatcher) flushAll() {
	b.mu.Lock()
	pending := make(map[batchKey]*pendingBatch, len(b.pending))
	for key, p := range b.pending {
		p.timer.Stop()
		pending[key] = p
	}
	b.mu.Unlock()
	for key, p := range pending {
		b.flush(key, p)
	}
	b.sending.Wait()
}
