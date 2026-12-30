package engine

import (
	"context"
	"time"
)

type timerEntry struct {
	timer    *time.Timer
	interval bool
	delay    time.Duration
}

// eventLoop keeps all Goja VM execution strictly on the single calling goroutine.
// Background goroutines (timers, net/http) send work back through the tasks channel.
type eventLoop struct {
	engine     *Engine
	tasks      chan func() error
	microtasks []func() error
	timers     map[int64]*timerEntry
	nextID     int64
	active     int
	ctx        context.Context
	cancel     context.CancelFunc
	closers    []func()
}

func newEventLoop(e *Engine) *eventLoop {
	ctx, cancel := context.WithCancel(context.Background())
	return &eventLoop{
		engine: e,
		tasks:  make(chan func() error, 16),
		timers: make(map[int64]*timerEntry),
		ctx:    ctx,
		cancel: cancel,
	}
}

func (l *eventLoop) startRun(timeout time.Duration) {
	l.cancelAll()

	if timeout > 0 {
		l.ctx, l.cancel = context.WithTimeout(context.Background(), timeout)
	} else {
		l.ctx, l.cancel = context.WithCancel(context.Background())
	}
	l.tasks = make(chan func() error, 16)
	l.timers = make(map[int64]*timerEntry)
	l.microtasks = nil
	l.closers = nil
	l.active = 0
}

func (l *eventLoop) onCancel(fn func()) {
	l.closers = append(l.closers, fn)
}

func (l *eventLoop) enqueueMicrotask(fn func() error) {
	l.microtasks = append(l.microtasks, fn)
}

func (l *eventLoop) drainMicrotasks() error {
	for len(l.microtasks) > 0 {
		fn := l.microtasks[0]
		l.microtasks[0] = nil
		l.microtasks = l.microtasks[1:]

		if err := fn(); err != nil {
			return err
		}
	}
	return nil
}

func (l *eventLoop) drain() error {
	for len(l.microtasks) > 0 || l.active > 0 {
		if err := l.drainMicrotasks(); err != nil {
			return err
		}
		if l.active == 0 {
			return nil
		}

		select {
		case task := <-l.tasks:
			if err := task(); err != nil {
				return err
			}
		case <-l.ctx.Done():
			return l.ctx.Err()
		}
	}
	return nil
}

func (l *eventLoop) cancelAll() {
	if l.cancel != nil {
		l.cancel()
	}
	closers := l.closers
	l.closers = nil
	for _, fn := range closers {
		fn()
	}
	for id, entry := range l.timers {
		entry.timer.Stop()
		delete(l.timers, id)
	}
	l.microtasks = nil
	l.active = 0
}
