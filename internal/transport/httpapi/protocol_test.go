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

func newTestServer(t *testing.T) (*httptest.Server, *metrics.Collector, *sqlite.DB) {
	t.Helper()
	workDir := t.TempDir()
	db, err := sqlite.Open(context.Background(), filepath.Join(workDir, "db.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })

	collector := metrics.NewCollector()
	h := NewHandler(Dependencies{
		NodeID:       "test-node",
		WatchDir:     filepath.Join(workDir, "watch"),
		FileRepo:     sqlite.NewFileRepository(db),
		VerRepo:      sqlite.NewVersionRepository(db),
		PeerRepo:     sqlite.NewPeerRepository(db),
		BlockRepo:    sqlite.NewBlockRepository(db),
		CAS:          cas.New(filepath.Join(workDir, "cas")),
		ConflictRepo: sqlite.NewConflictRepository(db),
		Metrics:      collector,
	})
	srv := httptest.NewServer(h.Router())
	t.Cleanup(srv.Close)
	return srv, collector, db
}

func TestProtocolEndpoint(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/v1/protocol")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var result map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	require.Equal(t, ProtocolVersion, result["protocol_version"])
	require.Equal(t, "test-node", result["node_id"])
	require.Contains(t, result["features"], "cdc")
}

func TestProtocolVersionHeader(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/v1/health")
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, ProtocolVersion, resp.Header.Get("X-SDSync-Protocol-Version"))
	require.Equal(t, "test-node", resp.Header.Get("X-SDSync-Node-ID"))
}

func TestMetricsResetEndpoint(t *testing.T) {
	t.Parallel()
	srv, collector, _ := newTestServer(t)

	collector.IncSyncSessionsTotal()
	collector.AddBytesSent(1000)
	collector.IncRetriesTotal()

	resp, err := http.Post(srv.URL+"/api/v1/metrics/reset", "application/json", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	s := collector.Snapshot()
	require.Equal(t, int64(0), s.SyncSessionsTotal)
	require.Equal(t, int64(0), s.BytesSentTotal)
	require.Equal(t, int64(0), s.RetriesTotal)
}

func TestHealthEndpoint(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/v1/health")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var health HealthResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&health))
	require.Equal(t, "test-node", health.NodeID)
	require.Equal(t, "ok", health.Status)
}

func TestPeersEndpoint(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/v1/peers")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var result PeersResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	require.NotNil(t, result.Peers)
}

func TestFilesEndpoint(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/v1/files")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var result FilesResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	require.NotNil(t, result.Files)
}

func TestMetricsWithNewFields(t *testing.T) {
	t.Parallel()
	srv, collector, _ := newTestServer(t)

	collector.IncSyncSessionsTotal()
	collector.AddBytesSent(500)
	collector.AddBytesReceived(300)
	collector.IncRetriesTotal()
	collector.AddBlocksSent(10)
	collector.AddBlocksReceived(5)
	collector.AddBlocksDeduplicated(2)

	resp, err := http.Get(srv.URL + "/api/v1/metrics")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var m MetricsResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&m))
	require.Equal(t, int64(1), m.SyncSessionsTotal)
	require.Equal(t, int64(500), m.BytesSentTotal)
	require.Equal(t, int64(300), m.BytesReceivedTotal)
	require.Equal(t, int64(1), m.RetriesTotal)
	require.Equal(t, int64(10), m.BlocksSentTotal)
	require.Equal(t, int64(5), m.BlocksReceivedTotal)
	require.Equal(t, int64(2), m.BlocksDeduplicatedTotal)
}

func TestSyncAnnounce_NewFile(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	announceReq := SyncAnnounceRequest{
		FromNodeID: "n2", FileID: "new-file", Path: "docs/new.txt",
		VersionID: "v1", MerkleRoot: "mr1", SizeBytes: 100, ChunkCount: 1,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	body, _ := json.Marshal(announceReq)
	resp, err := http.Post(srv.URL+"/api/v1/sync/announce", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var ar SyncAnnounceResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&ar))
	require.True(t, ar.Accepted)
	require.True(t, ar.NeedDiff)
}

func TestSyncDiff_EmptyHashes(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	body, _ := json.Marshal(SyncDiffRequest{FileID: "f1", VersionID: "v1", BlockHashes: []string{}})
	resp, err := http.Post(srv.URL+"/api/v1/sync/diff", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var d SyncDiffResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&d))
	require.Empty(t, d.MissingHashes)
	require.Equal(t, 0, d.AlreadyHaveCount)
}

func TestBlockGet_NotFound(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/v1/blocks/nonexistent")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestLatestVersion_NotFound(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	resp, err := http.Get(srv.URL + "/api/v1/files/nonexistent/versions/latest")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestVersionsEndpoint(t *testing.T) {
	t.Parallel()
	srv, _, db := newTestServer(t)

	now := time.Now().UTC()
	fileRepo := sqlite.NewFileRepository(db)
	verRepo := sqlite.NewVersionRepository(db)
	require.NoError(t, fileRepo.Upsert(context.Background(), domain.FileEntry{
		ID: "f1", Path: "a.txt", CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, verRepo.Create(context.Background(), domain.FileVersion{
		ID: "v1", FileID: "f1", NodeID: "n1", MerkleRoot: "mr1",
		SizeBytes: 100, ChunkCount: 1, CreatedAt: now,
	}, nil))

	resp, err := http.Get(srv.URL + "/api/v1/files/f1/versions")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var vr VersionsResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&vr))
	require.Len(t, vr.Versions, 1)
}

func TestBlocksBatch_Deduplication(t *testing.T) {
	t.Parallel()
	srv, collector, _ := newTestServer(t)

	payload := []byte("dedup-test-data")
	hash := blake3hash.Sum256Hex(payload)

	batchReq := BlocksBatchRequest{
		Blocks: []BlockPayloadDTO{{Hash: hash, DataB64: "ZGVkdXAtdGVzdC1kYXRh", SizeBytes: len(payload)}},
	}
	body, _ := json.Marshal(batchReq)

	resp1, err := http.Post(srv.URL+"/api/v1/blocks/batch", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	resp1.Body.Close()

	resp2, err := http.Post(srv.URL+"/api/v1/blocks/batch", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	resp2.Body.Close()

	s := collector.Snapshot()
	require.Equal(t, int64(1), s.BlocksDeduplicatedTotal)
}

func TestSyncFinalize_MissingFields(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	body, _ := json.Marshal(SyncFinalizeRequest{})
	resp, err := http.Post(srv.URL+"/api/v1/sync/finalize", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestSyncAnnounce_MissingFields(t *testing.T) {
	t.Parallel()
	srv, _, _ := newTestServer(t)

	body, _ := json.Marshal(SyncAnnounceRequest{})
	resp, err := http.Post(srv.URL+"/api/v1/sync/announce", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}
