package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"diploma/internal/app"
	"diploma/internal/config"
	"diploma/internal/logging"
	"diploma/internal/pidfile"
	"diploma/internal/portkill"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := logging.New(cfg.Log.Level, cfg.Log.Format)
	slog.SetDefault(logger)

	dataDir := filepath.Dir(cfg.Node.SQLitePath)
	pidPath := pidfile.Path(dataDir)
	if err := pidfile.ReplacePrevious(pidPath); err != nil {
		logger.Warn("could not replace previous instance", "pid_file", pidPath, "error", err)
	}
	if err := portkill.Release(cfg.Node.ListenAddr); err != nil {
		logger.Warn("could not release listen port", "addr", cfg.Node.ListenAddr, "error", err)
	}
	// Allow the OS to release listen port after SIGKILL/SIGTERM.
	time.Sleep(100 * time.Millisecond)

	application, err := app.New(cfg, logger)
	if err != nil {
		logger.Error("failed to bootstrap application", "error", err)
		os.Exit(1)
	}

	if err := application.Run(ctx); err != nil {
		logger.Error("application stopped with error", "error", err)
		os.Exit(1)
	}
}
