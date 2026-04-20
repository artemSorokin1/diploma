package watcher

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDebounceCollapsesBursts(t *testing.T) {
	t.Parallel()

	in := make(chan Event, 32)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	out := Debounce(ctx, in, 50*time.Millisecond)
	for range 5 {
		in <- Event{RelativePath: "a.txt"}
	}
	time.Sleep(80 * time.Millisecond)
	e := requireOne(t, out, 2*time.Second)
	require.Equal(t, "a.txt", e.RelativePath)
	requireEmpty(t, out, 100*time.Millisecond)
}

func TestDebounceFlushesOnClose(t *testing.T) {
	t.Parallel()

	in := make(chan Event, 8)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	out := Debounce(ctx, in, time.Hour)
	in <- Event{RelativePath: "b.bin"}
	close(in)
	e := requireOne(t, out, 2*time.Second)
	require.Equal(t, "b.bin", e.RelativePath)
}

func requireOne(t *testing.T, out <-chan Event, wait time.Duration) Event {
	t.Helper()
	select {
	case e := <-out:
		return e
	case <-time.After(wait):
		t.Fatal("expected an event")
	}
	panic("unreachable")
}

func requireEmpty(t *testing.T, out <-chan Event, wait time.Duration) {
	t.Helper()
	select {
	case e, ok := <-out:
		if ok {
			t.Fatalf("unexpected event: %#v", e)
		}
	case <-time.After(wait):
	}
}
