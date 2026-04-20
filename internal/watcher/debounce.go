package watcher

import (
	"context"
	"sync"
	"time"
)

// Debounce collapses bursts of events for the same path (e.g. while a file is being written).
// After delay passes with no further events for that path, one Event is emitted.
func Debounce(ctx context.Context, in <-chan Event, delay time.Duration) <-chan Event {
	out := make(chan Event, 64)
	go func() {
		defer close(out)

		type pend struct {
			timer *time.Timer
		}
		var mu sync.Mutex
		pending := make(map[string]*pend)

		flushClosed := func() {
			mu.Lock()
			rels := make([]string, 0, len(pending))
			for rel, p := range pending {
				p.timer.Stop()
				rels = append(rels, rel)
			}
			clear(pending)
			mu.Unlock()
			for _, rel := range rels {
				select {
				case out <- Event{RelativePath: rel}:
				case <-ctx.Done():
					return
				}
			}
		}

		for {
			select {
			case <-ctx.Done():
				mu.Lock()
				for _, p := range pending {
					p.timer.Stop()
				}
				mu.Unlock()
				return
			case e, ok := <-in:
				if !ok {
					flushClosed()
					return
				}
				mu.Lock()
				if prev, exists := pending[e.RelativePath]; exists {
					prev.timer.Stop()
				}
				rel := e.RelativePath
				t := time.AfterFunc(delay, func() {
					mu.Lock()
					delete(pending, rel)
					mu.Unlock()
					select {
					case out <- Event{RelativePath: rel}:
					case <-ctx.Done():
					}
				})
				pending[rel] = &pend{timer: t}
				mu.Unlock()
			}
		}
	}()
	return out
}
