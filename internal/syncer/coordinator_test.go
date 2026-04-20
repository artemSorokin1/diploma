package syncer

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"diploma/internal/chunker"
	"diploma/internal/domain"
	"diploma/internal/merkle"
	"diploma/internal/metrics"
	"diploma/internal/storage/cas"
	"diploma/internal/storage/sqlite"
	"diploma/internal/transport/httpapi"
	"diploma/internal/versioning"

	"github.com/stretchr/testify/require"
)

func TestCoordinatorSuppressesEvent(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	watchDir := filepath.Join(workDir, "watch")
	require.NoError(t, os.MkdirAll(watchDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(watchDir, "synced.txt"), []byte("remote data"), 0o644))

	db, err := sqlite.Open(context.Background(), filepath.Join(workDir, "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	cdc, err := chunker.New(4, 8, 16)
	require.NoError(t, err)
	manager := versioning.NewManager("n1",
		sqlite.NewFileRepository(db),
		sqlite.NewVersionRepository(db),
		sqlite.NewBlockRepository(db),
		cas.New(filepath.Join(workDir, "cas")),
		merkle.NewService(),
	)
	collector := metrics.NewCollector()

	coord := NewCoordinator(
		watchDir, cdc, manager,
		sqlite.NewPeerRepository(db), cas.New(filepath.Join(workDir, "cas")),
		sqlite.NewSyncSessionRepository(db),
		NewPeerClient(2*time.Second), slog.Default(), collector,
	)

	coord.SuppressNextChange("synced.txt")
	require.NoError(t, coord.OnLocalFileChanged(context.Background(), "synced.txt"))

	snap := collector.Snapshot()
	require.Equal(t, int64(0), snap.SyncSessionsTotal, "suppressed event should not count as sync session")
}

func TestCoordinatorSkipsDirectories(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	watchDir := filepath.Join(workDir, "watch")
	require.NoError(t, os.MkdirAll(filepath.Join(watchDir, "subdir"), 0o755))

	db, err := sqlite.Open(context.Background(), filepath.Join(workDir, "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	cdc, err := chunker.New(4, 8, 16)
	require.NoError(t, err)
	manager := versioning.NewManager("n1",
		sqlite.NewFileRepository(db),
		sqlite.NewVersionRepository(db),
		sqlite.NewBlockRepository(db),
		cas.New(filepath.Join(workDir, "cas")),
		merkle.NewService(),
	)

	coord := NewCoordinator(
		watchDir, cdc, manager,
		sqlite.NewPeerRepository(db), cas.New(filepath.Join(workDir, "cas")),
		sqlite.NewSyncSessionRepository(db),
		NewPeerClient(2*time.Second), slog.Default(), metrics.NewCollector(),
	)
	require.NoError(t, coord.OnLocalFileChanged(context.Background(), "subdir"))
}

func TestCoordinatorOnLocalFileChangedCreatesVersionAndAnnounces(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	watchDir := filepath.Join(workDir, "watch")
	require.NoError(t, os.MkdirAll(watchDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(watchDir, "a.txt"), []byte("hello sync"), 0o644))

	db, err := sqlite.Open(context.Background(), filepath.Join(workDir, "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	var announceCount int
	var diffCount int
	var batchCount int
	var finalizeCount int
	peerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := decompressBody(r)
		switch r.URL.Path {
		case "/api/v1/sync/announce":
			announceCount++
			_ = json.NewDecoder(body).Decode(&httpapi.SyncAnnounceRequest{})
			_ = json.NewEncoder(w).Encode(httpapi.SyncAnnounceResponse{Accepted: true, NeedDiff: true})
		case "/api/v1/sync/diff":
			diffCount++
			var req httpapi.SyncDiffRequest
			_ = json.NewDecoder(body).Decode(&req)
			_ = json.NewEncoder(w).Encode(httpapi.SyncDiffResponse{
				MissingHashes:    req.BlockHashes,
				AlreadyHaveCount: 0,
			})
		case "/api/v1/blocks/batch":
			batchCount++
			_ = json.NewDecoder(body).Decode(&httpapi.BlocksBatchRequest{})
			_ = json.NewEncoder(w).Encode(httpapi.BlocksBatchResponse{Stored: []string{}, Rejected: []string{}})
		case "/api/v1/sync/finalize":
			finalizeCount++
			_ = json.NewDecoder(body).Decode(&httpapi.SyncFinalizeRequest{})
			_ = json.NewEncoder(w).Encode(httpapi.SyncFinalizeResponse{Applied: true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer peerSrv.Close()

	peerRepo := sqlite.NewPeerRepository(db)
	require.NoError(t, peerRepo.Upsert(context.Background(), domain.Peer{
		ID:      "peer-1",
		BaseURL: peerSrv.URL,
		Active:  true,
	}))

	fileRepo := sqlite.NewFileRepository(db)
	verRepo := sqlite.NewVersionRepository(db)
	blockRepo := sqlite.NewBlockRepository(db)
	casStore := cas.New(filepath.Join(workDir, "cas"))
	cdc, err := chunker.New(4, 8, 16)
	require.NoError(t, err)
	manager := versioning.NewManager("n1", fileRepo, verRepo, blockRepo, casStore, merkle.NewService())
	collector := metrics.NewCollector()

	syncSessionRepo := sqlite.NewSyncSessionRepository(db)
	coord := NewCoordinator(
		watchDir,
		cdc,
		manager,
		peerRepo,
		casStore,
		syncSessionRepo,
		NewPeerClient(2*time.Second),
		slog.Default(),
		collector,
	)
	require.NoError(t, coord.OnLocalFileChanged(context.Background(), "a.txt"))

	files, err := fileRepo.List(context.Background())
	require.NoError(t, err)
	require.Len(t, files, 1)

	versions, err := verRepo.ListByFileID(context.Background(), files[0].ID)
	require.NoError(t, err)
	require.Len(t, versions, 1)
	require.Equal(t, 1, announceCount)
	require.Equal(t, 1, diffCount)
	require.Equal(t, 1, batchCount)
	require.Equal(t, 1, finalizeCount)

	snap := collector.Snapshot()
	require.Equal(t, int64(1), snap.SyncSessionsTotal)
	require.Greater(t, snap.BytesSentTotal, int64(0))
	require.GreaterOrEqual(t, snap.LastSyncDurationMS, int64(0))
}
