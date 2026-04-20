package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"diploma/internal/chunker"
	"diploma/internal/config"
	"diploma/internal/domain"
	"diploma/internal/merkle"
	"diploma/internal/metrics"
	"diploma/internal/pidfile"
	"diploma/internal/portkill"
	"diploma/internal/storage/cas"
	"diploma/internal/storage/sqlite"
	"diploma/internal/syncer"
	"diploma/internal/transport/httpapi"
	"diploma/internal/versioning"
	"diploma/internal/watcher"
)

type App struct {
	cfg         config.Config
	logger      *slog.Logger
	httpServer  *http.Server
	pidPath     string
	db          *sqlite.DB
	casStore    *cas.Store
	coordinator *syncer.Coordinator
	fileWatcher *watcher.FSNotifyWatcher
}

func New(cfg config.Config, logger *slog.Logger) (*App, error) {
	if logger == nil {
		return nil, errors.New("logger is nil")
	}
	if err := os.MkdirAll(cfg.Node.CASDir, 0o755); err != nil {
		return nil, fmt.Errorf("create cas dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.Node.SQLitePath), 0o755); err != nil {
		return nil, fmt.Errorf("create sqlite dir: %w", err)
	}

	db, err := sqlite.Open(context.Background(), cfg.Node.SQLitePath)
	if err != nil {
		return nil, err
	}

	casStore := cas.New(cfg.Node.CASDir)

	fileRepo := sqlite.NewFileRepository(db)
	verRepo := sqlite.NewVersionRepository(db)
	peerRepo := sqlite.NewPeerRepository(db)
	blockRepo := sqlite.NewBlockRepository(db)
	conflictRepo := sqlite.NewConflictRepository(db)

	if err := seedPeers(context.Background(), peerRepo, cfg.Node.Peers); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("seed peers: %w", err)
	}

	cdc, err := chunker.New(cfg.CDC.MinBytes, cfg.CDC.AvgBytes, cfg.CDC.MaxBytes)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	verManager := versioning.NewManager(cfg.Node.ID, fileRepo, verRepo, blockRepo, casStore, merkle.NewService())
	peerClient := syncer.NewPeerClient(cfg.Sync.RequestTimeout)
	syncSessionRepo := sqlite.NewSyncSessionRepository(db)
	collector := metrics.NewCollector()
	coordinator := syncer.NewCoordinator(cfg.Node.WatchDir, cdc, verManager, peerRepo, casStore, syncSessionRepo, peerClient, logger, collector)
	fileWatcher := watcher.NewFSNotifyWatcher(cfg.Node.WatchDir, logger)

	handler := httpapi.NewHandler(httpapi.Dependencies{
		NodeID:       cfg.Node.ID,
		WatchDir:     cfg.Node.WatchDir,
		FileRepo:     fileRepo,
		VerRepo:      verRepo,
		PeerRepo:     peerRepo,
		BlockRepo:    blockRepo,
		CAS:          casStore,
		ConflictRepo: conflictRepo,
		Metrics:      collector,
		Guard:        coordinator,
		Logger:       logger,
	})

	srv := &http.Server{
		Addr:              cfg.Node.ListenAddr,
		Handler:           handler.Router(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	return &App{
		cfg:         cfg,
		logger:      logger,
		httpServer:  srv,
		pidPath:     pidfile.Path(filepath.Dir(cfg.Node.SQLitePath)),
		db:          db,
		casStore:    casStore,
		coordinator: coordinator,
		fileWatcher: fileWatcher,
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	a.logger.Info("starting sdsync node",
		"node_id", a.cfg.Node.ID,
		"listen_addr", a.cfg.Node.ListenAddr,
		"watch_dir", a.cfg.Node.WatchDir,
		"cas_dir", a.cfg.Node.CASDir,
		"sqlite_path", a.cfg.Node.SQLitePath,
	)

	events, watcherErrs, err := a.fileWatcher.Start(ctx)
	if err != nil {
		return err
	}
	events = watcher.Debounce(ctx, events, 300*time.Millisecond)

	errCh := make(chan error, 1)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case e, ok := <-events:
				if !ok {
					return
				}
				if err := a.coordinator.OnLocalFileChanged(ctx, e.RelativePath); err != nil {
					a.logger.Error("failed to process file event", "path", e.RelativePath, "error", err)
				}
			case werr, ok := <-watcherErrs:
				if !ok {
					return
				}
				a.logger.Warn("watcher error", "error", werr)
			}
		}
	}()

	var ln net.Listener
	var listenErr error
	for attempt := 0; attempt < 6; attempt++ {
		ln, listenErr = net.Listen("tcp", a.cfg.Node.ListenAddr)
		if listenErr == nil {
			break
		}
		if !isListenAddrInUse(listenErr) || attempt == 5 {
			break
		}
		a.logger.Warn("listen port busy, releasing and retrying",
			"addr", a.cfg.Node.ListenAddr, "attempt", attempt+1, "error", listenErr)
		_ = portkill.Release(a.cfg.Node.ListenAddr)
		time.Sleep(200 * time.Millisecond)
	}
	if listenErr != nil {
		return fmt.Errorf("listen %s: %w", a.cfg.Node.ListenAddr, listenErr)
	}
	if err := pidfile.Write(a.pidPath); err != nil {
		_ = ln.Close()
		return fmt.Errorf("pid file %s: %w", a.pidPath, err)
	}

	go func() {
		defer pidfile.Remove(a.pidPath)
		err := a.httpServer.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		a.logger.Info("shutdown signal received")
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutCancel()
		if err := a.httpServer.Shutdown(shutCtx); err != nil {
			a.logger.Error("http server shutdown error", "error", err)
		}
		return a.db.Close()
	case err := <-errCh:
		return err
	}
}

func isListenAddrInUse(err error) bool {
	if err == nil {
		return false
	}
	if strings.Contains(err.Error(), "address already in use") {
		return true
	}
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Err != nil && errors.Is(opErr.Err, syscall.EADDRINUSE)
}

func seedPeers(ctx context.Context, peerRepo domain.PeerRepository, peers []string) error {
	for i, p := range peers {
		if p == "" {
			continue
		}
		peer := domain.Peer{
			ID:      "peer-" + strconv.Itoa(i+1),
			BaseURL: p,
			Active:  true,
		}
		if err := peerRepo.Upsert(ctx, peer); err != nil {
			return err
		}
	}
	return nil
}
