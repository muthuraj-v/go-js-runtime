package engine

import (
	"sync"

	"github.com/dop251/goja"
)

// Pool reuses initialized Engine instances to avoid rebuilding every built-in
// global on high-throughput or concurrent goroutine workloads.
//
// Pooled engines share JavaScript global scope across uses (matching sync.Pool
// conventions), so use Pool for stateless or trusted scripts and call Reset()
// or New() whenever strict isolation between runs is required.
type Pool struct {
	pool      sync.Pool
	configure func(*Engine)
}

// NewPool creates an Engine pool. The optional configure callback runs once
// when a fresh Engine is constructed.
func NewPool(configure func(*Engine)) *Pool {
	p := &Pool{configure: configure}
	p.pool.New = func() any {
		e := New()
		if p.configure != nil {
			p.configure(e)
		}
		return e
	}
	return p
}

// Acquire returns a reusable Engine from the pool.
func (p *Pool) Acquire() *Engine {
	return p.pool.Get().(*Engine)
}

// Release cancels any leftover timers or servers, clears per-run buffers, and
// returns the Engine to the pool.
func (p *Pool) Release(e *Engine) {
	if e == nil {
		return
	}
	if e.loop != nil {
		e.loop.cancelAll()
	}
	e.output.Reset()
	e.outputWriter = nil
	if e.rejections != nil {
		e.rejections.reset()
	}
	if len(e.abortSignals) > 0 {
		e.abortSignals = make(map[*goja.Object]*abortState)
	}
	if len(e.loadedFiles) > 0 {
		e.loadedFiles = make(map[string]struct{})
	}
	p.pool.Put(e)
}
