package engine

import (
	"fmt"
	"strings"

	"github.com/dop251/goja"
)

type rejectionTracker struct {
	order     []*goja.Promise
	unhandled map[*goja.Promise]struct{}
}

func newRejectionTracker() *rejectionTracker {
	return &rejectionTracker{
		unhandled: make(map[*goja.Promise]struct{}),
	}
}

func setupRejectionTracker(e *Engine) {
	rt := e.rejections
	e.vm.SetPromiseRejectionTracker(func(p *goja.Promise, op goja.PromiseRejectionOperation) {
		switch op {
		case goja.PromiseRejectionReject:
			if _, exists := rt.unhandled[p]; !exists {
				rt.unhandled[p] = struct{}{}
				rt.order = append(rt.order, p)
			}
		case goja.PromiseRejectionHandle:
			delete(rt.unhandled, p)
		}
	})
}

func (rt *rejectionTracker) reset() {
	rt.order = nil
	for k := range rt.unhandled {
		delete(rt.unhandled, k)
	}
}

func (rt *rejectionTracker) flush() error {
	if len(rt.unhandled) == 0 {
		rt.order = nil
		return nil
	}

	var msgs []string
	for _, p := range rt.order {
		if _, ok := rt.unhandled[p]; !ok {
			continue
		}
		msgs = append(msgs, formatValue(p.Result(), false))
	}
	rt.reset()

	return fmt.Errorf("unhandled promise rejection: %s", strings.Join(msgs, "; "))
}
