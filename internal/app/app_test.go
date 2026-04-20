package app

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"diploma/internal/config"

	"github.com/stretchr/testify/require"
)

func TestNew_NilLogger(t *testing.T) {
	t.Parallel()
	_, err := New(config.Default(), nil)
	require.Error(t, err)
}

func TestNew_ValidConfig(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{
		Node: config.NodeConfig{
			ID:         "test-node",
			ListenAddr: ":0",
			WatchDir:   filepath.Join(dir, "watch"),
			CASDir:     filepath.Join(dir, "cas"),
			SQLitePath: filepath.Join(dir, "data", "sdsync.db"),
			Peers:      []string{},
		},
		Log: config.LogConfig{Level: "info", Format: "text"},
		CDC: config.CDCConfig{MinBytes: 1024, AvgBytes: 2048, MaxBytes: 4096},
		Sync: config.SyncConfig{
			PullInterval:   10 * time.Second,
			RequestTimeout: 5 * time.Second,
		},
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	app, err := New(cfg, logger)
	require.NoError(t, err)
	require.NotNil(t, app)
}

func TestNew_WithPeers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{
		Node: config.NodeConfig{
			ID:         "test-node",
			ListenAddr: ":0",
			WatchDir:   filepath.Join(dir, "watch"),
			CASDir:     filepath.Join(dir, "cas"),
			SQLitePath: filepath.Join(dir, "data", "sdsync.db"),
			Peers:      []string{"http://localhost:8082", "http://localhost:8083"},
		},
		Log: config.LogConfig{Level: "info", Format: "text"},
		CDC: config.CDCConfig{MinBytes: 1024, AvgBytes: 2048, MaxBytes: 4096},
		Sync: config.SyncConfig{
			PullInterval:   10 * time.Second,
			RequestTimeout: 5 * time.Second,
		},
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	app, err := New(cfg, logger)
	require.NoError(t, err)
	require.NotNil(t, app)
}

func TestApp_RunAndShutdown(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{
		Node: config.NodeConfig{
			ID:         "test-node",
			ListenAddr: ":0",
			WatchDir:   filepath.Join(dir, "watch"),
			CASDir:     filepath.Join(dir, "cas"),
			SQLitePath: filepath.Join(dir, "data", "sdsync.db"),
			Peers:      []string{},
		},
		Log: config.LogConfig{Level: "info", Format: "text"},
		CDC: config.CDCConfig{MinBytes: 1024, AvgBytes: 2048, MaxBytes: 4096},
		Sync: config.SyncConfig{
			PullInterval:   10 * time.Second,
			RequestTimeout: 5 * time.Second,
		},
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	application, err := New(cfg, logger)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- application.Run(ctx)
	}()

	time.Sleep(200 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("app did not shut down in time")
	}
}

func TestIsListenAddrInUse(t *testing.T) {
	t.Parallel()
	require.False(t, isListenAddrInUse(nil))
}

func TestSeedPeers_Empty(t *testing.T) {
	t.Parallel()
	require.NoError(t, seedPeers(context.Background(), nil, []string{}))
}
