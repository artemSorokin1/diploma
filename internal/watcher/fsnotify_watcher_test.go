package watcher

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFSNotifyWatcherCreateEvent(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	w := NewFSNotifyWatcher(root, slog.Default())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	events, errs, err := w.Start(ctx)
	require.NoError(t, err)

	target := filepath.Join(root, "a.txt")
	require.NoError(t, os.WriteFile(target, []byte("hello"), 0o644))

	timeout := time.After(2 * time.Second)
	for {
		select {
		case ev := <-events:
			require.Equal(t, "a.txt", ev.RelativePath)
			return
		case err := <-errs:
			require.NoError(t, err)
		case <-timeout:
			t.Fatal("did not receive watcher event in time")
		}
	}
}
