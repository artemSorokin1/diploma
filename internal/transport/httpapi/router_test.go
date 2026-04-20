package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"diploma/internal/domain"
	"diploma/internal/metrics"
	"diploma/internal/storage/cas"
	"diploma/internal/storage/sqlite"
	"diploma/pkg/blake3hash"

	"github.com/stretchr/testify/require"
)

func TestBlocksHasAndGetBlock(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	db, err := sqlite.Open(context.Background(), filepath.Join(workDir, "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	blockRepo := sqlite.NewBlockRepository(db)
	casStore := cas.New(filepath.Join(workDir, "cas"))
	require.NoError(t, casStore.Put(context.Background(), "h1", []byte("data-1")))
	require.NoError(t, blockRepo.SaveBlockMetadata(context.Background(), domain.Block{
		Hash:      "h1",
		SizeBytes: 6,
		CASPath:   casStore.RelativePath("h1"),
		CreatedAt: time.Now().UTC(),
	}))

	h := NewHandler(Dependencies{
		NodeID:       "n1",
		WatchDir:     "",
		FileRepo:     sqlite.NewFileRepository(db),
		VerRepo:      sqlite.NewVersionRepository(db),
		PeerRepo:     sqlite.NewPeerRepository(db),
		BlockRepo:    blockRepo,
		CAS:          casStore,
		ConflictRepo: sqlite.NewConflictRepository(db),
		Metrics:      metrics.NewCollector(),
	})
	srv := httptest.NewServer(h.Router())
	defer srv.Close()

	reqBody, err := json.Marshal(BlocksHasRequest{Hashes: []string{"h1", "h2"}})
	require.NoError(t, err)
	resp, err := http.Post(srv.URL+"/api/v1/blocks/has", "application/json", bytes.NewReader(reqBody))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var hasResp BlocksHasResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&hasResp))
	require.Equal(t, []string{"h1"}, hasResp.Present)
	require.Equal(t, []string{"h2"}, hasResp.Missing)

	getResp, err := http.Get(srv.URL + "/api/v1/blocks/h1")
	require.NoError(t, err)
	defer getResp.Body.Close()
	require.Equal(t, http.StatusOK, getResp.StatusCode)

	diffBody, err := json.Marshal(SyncDiffRequest{
		FileID:      "f1",
		VersionID:   "v1",
		BlockHashes: []string{"h1", "h2"},
	})
	require.NoError(t, err)
	diffResp, err := http.Post(srv.URL+"/api/v1/sync/diff", "application/json", bytes.NewReader(diffBody))
	require.NoError(t, err)
	defer diffResp.Body.Close()
	require.Equal(t, http.StatusOK, diffResp.StatusCode)
	var d SyncDiffResponse
	require.NoError(t, json.NewDecoder(diffResp.Body).Decode(&d))
	require.Equal(t, []string{"h2"}, d.MissingHashes)
	require.Equal(t, 1, d.AlreadyHaveCount)
}

func TestBlocksBatchAndFinalize(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	db, err := sqlite.Open(context.Background(), filepath.Join(workDir, "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	h := NewHandler(Dependencies{
		NodeID:       "n2",
		WatchDir:     filepath.Join(workDir, "watch"),
		FileRepo:     sqlite.NewFileRepository(db),
		VerRepo:      sqlite.NewVersionRepository(db),
		PeerRepo:     sqlite.NewPeerRepository(db),
		BlockRepo:    sqlite.NewBlockRepository(db),
		CAS:          cas.New(filepath.Join(workDir, "cas")),
		ConflictRepo: sqlite.NewConflictRepository(db),
		Metrics:      metrics.NewCollector(),
	})
	srv := httptest.NewServer(h.Router())
	defer srv.Close()

	payload := []byte("hello-finalize")
	hash := blake3hash.Sum256Hex(payload)
	batchReq := BlocksBatchRequest{
		Blocks: []BlockPayloadDTO{
			{Hash: hash, DataB64: "aGVsbG8tZmluYWxpemU=", SizeBytes: len(payload)},
		},
	}
	body, err := json.Marshal(batchReq)
	require.NoError(t, err)
	batchResp, err := http.Post(srv.URL+"/api/v1/blocks/batch", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer batchResp.Body.Close()
	require.Equal(t, http.StatusOK, batchResp.StatusCode)

	finalReq := SyncFinalizeRequest{
		FileID:       "f-final",
		Path:         "docs/final.txt",
		VersionID:    "v-final",
		MerkleRoot:   hash,
		SourceNodeID: "n1",
		CreatedAt:    time.Now().UTC().Format(time.RFC3339),
		Blocks: []VersionBlockRefDTO{
			{Index: 0, Hash: hash, OffsetBytes: 0, LengthBytes: len(payload)},
		},
	}
	finalBody, err := json.Marshal(finalReq)
	require.NoError(t, err)
	finalResp, err := http.Post(srv.URL+"/api/v1/sync/finalize", "application/json", bytes.NewReader(finalBody))
	require.NoError(t, err)
	defer finalResp.Body.Close()
	require.Equal(t, http.StatusOK, finalResp.StatusCode)

	latestResp, err := http.Get(srv.URL + "/api/v1/files/f-final/versions/latest")
	require.NoError(t, err)
	defer latestResp.Body.Close()
	require.Equal(t, http.StatusOK, latestResp.StatusCode)
}

func TestBlocksBatchRejectsInvalidHash(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	db, err := sqlite.Open(context.Background(), filepath.Join(workDir, "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	collector := metrics.NewCollector()
	h := NewHandler(Dependencies{
		NodeID:       "n1",
		WatchDir:     "",
		FileRepo:     sqlite.NewFileRepository(db),
		VerRepo:      sqlite.NewVersionRepository(db),
		PeerRepo:     sqlite.NewPeerRepository(db),
		BlockRepo:    sqlite.NewBlockRepository(db),
		CAS:          cas.New(filepath.Join(workDir, "cas")),
		ConflictRepo: sqlite.NewConflictRepository(db),
		Metrics:      collector,
	})
	srv := httptest.NewServer(h.Router())
	defer srv.Close()

	payload := []byte("test-data")
	correctHash := blake3hash.Sum256Hex(payload)
	batchReq := BlocksBatchRequest{
		Blocks: []BlockPayloadDTO{
			{Hash: "invalid-hash", DataB64: "dGVzdC1kYXRh", SizeBytes: len(payload)},
			{Hash: correctHash, DataB64: "dGVzdC1kYXRh", SizeBytes: len(payload)},
		},
	}
	body, err := json.Marshal(batchReq)
	require.NoError(t, err)
	resp, err := http.Post(srv.URL+"/api/v1/blocks/batch", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var batchResp BlocksBatchResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&batchResp))
	require.Equal(t, []string{correctHash}, batchResp.Stored)
	require.Equal(t, []string{"invalid-hash"}, batchResp.Rejected)

	snap := collector.Snapshot()
	require.Equal(t, int64(1), snap.IntegrityFailuresTotal)
}

func TestConflictsListEndpoint(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	db, err := sqlite.Open(context.Background(), filepath.Join(workDir, "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := sqlite.NewFileRepository(db)
	conflictRepo := sqlite.NewConflictRepository(db)

	now := time.Now().UTC()
	require.NoError(t, fileRepo.Upsert(context.Background(), domain.FileEntry{
		ID: "f1", Path: "a.txt", CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, conflictRepo.Create(context.Background(), domain.ConflictRecord{
		ID: "c1", FileID: "f1", LocalVersionID: "v1", RemoteVersionID: "v2",
		DetectedAt: now, Status: domain.ConflictStatusOpen,
	}))

	h := NewHandler(Dependencies{
		NodeID:       "n1",
		FileRepo:     fileRepo,
		VerRepo:      sqlite.NewVersionRepository(db),
		PeerRepo:     sqlite.NewPeerRepository(db),
		BlockRepo:    sqlite.NewBlockRepository(db),
		CAS:          cas.New(filepath.Join(workDir, "cas")),
		ConflictRepo: conflictRepo,
		Metrics:      metrics.NewCollector(),
	})
	srv := httptest.NewServer(h.Router())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/conflicts")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var listResp ConflictsListResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&listResp))
	require.Len(t, listResp.Conflicts, 1)
	require.Equal(t, "c1", listResp.Conflicts[0].ID)
	require.Equal(t, "open", listResp.Conflicts[0].Status)
}

func TestSyncAnnounceDetectConflictAndResolve(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	db, err := sqlite.Open(context.Background(), filepath.Join(workDir, "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := sqlite.NewFileRepository(db)
	versionRepo := sqlite.NewVersionRepository(db)
	conflictRepo := sqlite.NewConflictRepository(db)

	now := time.Now().UTC()
	file := domain.FileEntry{
		ID:        "f1",
		Path:      "docs/a.txt",
		CreatedAt: now,
		UpdatedAt: now,
	}
	require.NoError(t, fileRepo.Upsert(context.Background(), file))
	require.NoError(t, versionRepo.Create(context.Background(), domain.FileVersion{
		ID:         "v-local",
		FileID:     file.ID,
		NodeID:     "n1",
		Parents:    nil,
		MerkleRoot: "m-local",
		SizeBytes:  10,
		ChunkCount: 1,
		CreatedAt:  now,
	}, nil))

	h := NewHandler(Dependencies{
		NodeID:       "n1",
		WatchDir:     "",
		FileRepo:     fileRepo,
		VerRepo:      versionRepo,
		PeerRepo:     sqlite.NewPeerRepository(db),
		BlockRepo:    sqlite.NewBlockRepository(db),
		CAS:          cas.New(filepath.Join(workDir, "cas")),
		ConflictRepo: conflictRepo,
		Metrics:      metrics.NewCollector(),
	})
	srv := httptest.NewServer(h.Router())
	defer srv.Close()

	announceReq := SyncAnnounceRequest{
		FromNodeID:       "n2",
		FileID:           "f1",
		Path:             "docs/a.txt",
		VersionID:        "v-remote",
		ParentVersionIDs: []string{"v-other-parent"},
		MerkleRoot:       "m-remote",
		SizeBytes:        10,
		ChunkCount:       1,
		CreatedAt:        now.Format(time.RFC3339),
	}
	body, err := json.Marshal(announceReq)
	require.NoError(t, err)

	resp, err := http.Post(srv.URL+"/api/v1/sync/announce", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var announceResp SyncAnnounceResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&announceResp))
	require.True(t, announceResp.Accepted)
	require.False(t, announceResp.NeedDiff)
	require.Equal(t, "conflict_detected", announceResp.Reason)

	openConflicts, err := conflictRepo.ListOpen(context.Background())
	require.NoError(t, err)
	require.Len(t, openConflicts, 1)

	resolveBody, err := json.Marshal(ConflictResolveRequest{
		ConflictID: openConflicts[0].ID,
		Strategy:   "branch",
	})
	require.NoError(t, err)
	resolveResp, err := http.Post(srv.URL+"/api/v1/conflicts/resolve", "application/json", bytes.NewReader(resolveBody))
	require.NoError(t, err)
	defer resolveResp.Body.Close()
	require.Equal(t, http.StatusOK, resolveResp.StatusCode)

	var resolved ConflictResolveResponse
	require.NoError(t, json.NewDecoder(resolveResp.Body).Decode(&resolved))
	require.Equal(t, "resolved", resolved.Status)
	require.NotEmpty(t, resolved.ResolvedVersionID)

	metricsResp, err := http.Get(srv.URL + "/api/v1/metrics")
	require.NoError(t, err)
	defer metricsResp.Body.Close()
	require.Equal(t, http.StatusOK, metricsResp.StatusCode)
	var m MetricsResponse
	require.NoError(t, json.NewDecoder(metricsResp.Body).Decode(&m))
	require.Equal(t, int64(1), m.ConflictsTotal)
}
