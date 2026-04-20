package httpapi

import (
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"diploma/internal/conflict"
	"diploma/internal/diff"
	"diploma/internal/domain"
	"diploma/internal/integrity"
	"diploma/internal/merkle"
	"diploma/internal/metrics"
	"diploma/pkg/blake3hash"

	"github.com/go-chi/chi/v5"
)

const ProtocolVersion = "1.0"

type SyncGuard interface {
	SuppressNextChange(relPath string)
}

type Dependencies struct {
	NodeID       string
	WatchDir     string
	FileRepo     domain.FileRepository
	VerRepo      domain.VersionRepository
	PeerRepo     domain.PeerRepository
	BlockRepo    domain.BlockRepository
	CAS          domain.CASStore
	ConflictRepo domain.ConflictRepository
	Metrics      *metrics.Collector
	Guard        SyncGuard
	Logger       *slog.Logger
}

type Handler struct {
	deps             Dependencies
	diff             *diff.Service
	conflictResolver *conflict.Resolver
	logger           *slog.Logger
}

func NewHandler(deps Dependencies) *Handler {
	l := deps.Logger
	if l == nil {
		l = slog.Default()
	}
	return &Handler{
		deps:             deps,
		diff:             diff.NewService(deps.BlockRepo),
		conflictResolver: conflict.NewResolver(deps.ConflictRepo, deps.VerRepo, deps.BlockRepo),
		logger:           l,
	}
}

const maxRequestBodyBytes = 64 << 20 // 64 MiB

func (h *Handler) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
			if r.Header.Get("Content-Encoding") == "gzip" {
				gz, err := gzip.NewReader(r.Body)
				if err == nil {
					r.Body = io.NopCloser(gz)
				}
			}
			w.Header().Set("X-SDSync-Protocol-Version", ProtocolVersion)
			w.Header().Set("X-SDSync-Node-ID", h.deps.NodeID)
			next.ServeHTTP(w, r)
		})
	})
	r.Get("/api/v1/health", h.health)
	r.Get("/api/v1/peers", h.peers)
	r.Get("/api/v1/files", h.files)
	r.Get("/api/v1/files/{fileID}/versions/latest", h.latestVersion)
	r.Get("/api/v1/files/{fileID}/versions", h.versions)
	r.Post("/api/v1/sync/announce", h.syncAnnounce)
	r.Post("/api/v1/sync/diff", h.syncDiff)
	r.Post("/api/v1/blocks/has", h.blocksHas)
	r.Get("/api/v1/blocks/{hash}", h.blockGet)
	r.Post("/api/v1/blocks/batch", h.blocksBatch)
	r.Post("/api/v1/sync/finalize", h.syncFinalize)
	r.Get("/api/v1/conflicts", h.conflictsList)
	r.Post("/api/v1/conflicts/resolve", h.conflictsResolve)
	r.Get("/api/v1/metrics", h.metrics)
	r.Get("/api/v1/protocol", h.protocolInfo)
	r.Post("/api/v1/metrics/reset", h.metricsReset)
	return r
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, HealthResponse{
		NodeID: h.deps.NodeID,
		Status: "ok",
		Time:   time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *Handler) peers(w http.ResponseWriter, r *http.Request) {
	peers, err := h.deps.PeerRepo.ListActive(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]PeerDTO, 0, len(peers))
	for _, p := range peers {
		var lastSeen *string
		if p.LastSeenAt != nil {
			v := p.LastSeenAt.UTC().Format(time.RFC3339)
			lastSeen = &v
		}
		out = append(out, PeerDTO{
			ID:         p.ID,
			BaseURL:    p.BaseURL,
			LastSeenAt: lastSeen,
		})
	}
	writeJSON(w, http.StatusOK, PeersResponse{Peers: out})
}

func (h *Handler) files(w http.ResponseWriter, r *http.Request) {
	files, err := h.deps.FileRepo.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]FileDTO, 0, len(files))
	for _, f := range files {
		dto := FileDTO{ID: f.ID, Path: f.Path}
		latest, err := h.deps.VerRepo.GetLatestByFileID(r.Context(), f.ID)
		if err == nil {
			dto.LatestVersionID = latest.ID
		} else if !errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, FilesResponse{Files: out})
}

func (h *Handler) versions(w http.ResponseWriter, r *http.Request) {
	fileID := chi.URLParam(r, "fileID")
	versions, err := h.deps.VerRepo.ListByFileID(r.Context(), fileID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]VersionDTO, 0, len(versions))
	for _, v := range versions {
		out = append(out, toVersionDTO(v))
	}
	writeJSON(w, http.StatusOK, VersionsResponse{FileID: fileID, Versions: out})
}

func (h *Handler) latestVersion(w http.ResponseWriter, r *http.Request) {
	fileID := chi.URLParam(r, "fileID")
	latest, err := h.deps.VerRepo.GetLatestByFileID(r.Context(), fileID)
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, LatestVersionResponse{
		FileID:  fileID,
		Version: toVersionDTO(latest),
	})
}

func (h *Handler) syncAnnounce(w http.ResponseWriter, r *http.Request) {
	var req SyncAnnounceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.FileID == "" || req.VersionID == "" {
		writeError(w, http.StatusBadRequest, errors.New("file_id and version_id are required"))
		return
	}

	peerProto := r.Header.Get("X-SDSync-Protocol-Version")
	if peerProto != "" && peerProto != ProtocolVersion {
		h.logger.Warn("protocol version mismatch", "stage", "sync_announce",
			"peer_version", peerProto, "local_version", ProtocolVersion)
	}

	if localLatest, err := h.deps.VerRepo.GetLatestByFileID(r.Context(), req.FileID); err == nil {
		if req.VersionID != localLatest.ID && !contains(req.ParentVersionIDs, localLatest.ID) {
			h.logger.Info("conflict_detection", "stage", "conflict_detection",
				"file_id", req.FileID, "local_version", localLatest.ID,
				"remote_version", req.VersionID, "from_node", req.FromNodeID)
			rec := conflict.NewRecord(req.FileID, localLatest.ID, req.VersionID)
			if err := h.deps.ConflictRepo.Create(r.Context(), rec); err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			if h.deps.Metrics != nil {
				h.deps.Metrics.IncConflictsTotal()
			}
			writeJSON(w, http.StatusOK, SyncAnnounceResponse{
				Accepted: true,
				NeedDiff: false,
				Reason:   "conflict_detected",
			})
			return
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	h.logger.Info("sync_announce", "stage", "sync_announce",
		"file_id", req.FileID, "version_id", req.VersionID, "from_node", req.FromNodeID, "result", "accepted")
	writeJSON(w, http.StatusOK, SyncAnnounceResponse{
		Accepted: true,
		NeedDiff: true,
		Reason:   "accepted",
	})
}

func (h *Handler) syncDiff(w http.ResponseWriter, r *http.Request) {
	var req SyncDiffRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(req.BlockHashes) == 0 {
		writeJSON(w, http.StatusOK, SyncDiffResponse{MissingHashes: []string{}, AlreadyHaveCount: 0})
		return
	}
	missing, err := h.diff.MissingHashes(r.Context(), req.BlockHashes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, SyncDiffResponse{
		MissingHashes:    missing,
		AlreadyHaveCount: len(req.BlockHashes) - len(missing),
	})
}

func (h *Handler) blocksHas(w http.ResponseWriter, r *http.Request) {
	var req BlocksHasRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	missing, err := h.diff.MissingHashes(r.Context(), req.Hashes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	missingSet := make(map[string]struct{}, len(missing))
	for _, m := range missing {
		missingSet[m] = struct{}{}
	}
	present := make([]string, 0, len(req.Hashes)-len(missing))
	for _, hash := range req.Hashes {
		if _, ok := missingSet[hash]; !ok {
			present = append(present, hash)
		}
	}
	writeJSON(w, http.StatusOK, BlocksHasResponse{Present: present, Missing: missing})
}

func (h *Handler) blockGet(w http.ResponseWriter, r *http.Request) {
	hash := chi.URLParam(r, "hash")
	data, err := h.deps.CAS.Get(r.Context(), hash)
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Block-Hash", hash)
	w.Header().Set("X-Block-Size", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) metrics(w http.ResponseWriter, _ *http.Request) {
	if h.deps.Metrics == nil {
		writeJSON(w, http.StatusOK, MetricsResponse{})
		return
	}
	s := h.deps.Metrics.Snapshot()
	writeJSON(w, http.StatusOK, MetricsResponse{
		SyncSessionsTotal:       s.SyncSessionsTotal,
		BytesSentTotal:          s.BytesSentTotal,
		BytesReceivedTotal:      s.BytesReceivedTotal,
		ConflictsTotal:          s.ConflictsTotal,
		IntegrityFailuresTotal:  s.IntegrityFailuresTotal,
		RetriesTotal:            s.RetriesTotal,
		LastSyncDurationMS:      s.LastSyncDurationMS,
		BlocksSentTotal:         s.BlocksSentTotal,
		BlocksReceivedTotal:     s.BlocksReceivedTotal,
		BlocksDeduplicatedTotal: s.BlocksDeduplicatedTotal,
	})
}

func (h *Handler) blocksBatch(w http.ResponseWriter, r *http.Request) {
	var req BlocksBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	stored := make([]string, 0, len(req.Blocks))
	rejected := make([]string, 0)
	deduplicated := 0
	now := time.Now().UTC()
	for _, b := range req.Blocks {
		raw, err := base64.StdEncoding.DecodeString(b.DataB64)
		if err != nil {
			rejected = append(rejected, b.Hash)
			continue
		}
		if actual := blake3hash.Sum256Hex(raw); actual != b.Hash {
			if h.deps.Metrics != nil {
				h.deps.Metrics.IncIntegrityFailuresTotal()
			}
			rejected = append(rejected, b.Hash)
			continue
		}
		has, _ := h.deps.CAS.Has(r.Context(), b.Hash)
		if has {
			deduplicated++
		}
		if err := h.deps.CAS.Put(r.Context(), b.Hash, raw); err != nil {
			rejected = append(rejected, b.Hash)
			continue
		}
		if err := h.deps.BlockRepo.SaveBlockMetadata(r.Context(), domain.Block{
			Hash:      b.Hash,
			SizeBytes: len(raw),
			CASPath:   h.deps.CAS.RelativePath(b.Hash),
			CreatedAt: now,
		}); err != nil {
			rejected = append(rejected, b.Hash)
			continue
		}
		stored = append(stored, b.Hash)
	}
	if h.deps.Metrics != nil {
		var bytesTotal int64
		for _, b := range req.Blocks {
			bytesTotal += int64(b.SizeBytes)
		}
		h.deps.Metrics.AddBytesReceived(bytesTotal)
		h.deps.Metrics.AddBlocksReceived(int64(len(req.Blocks)))
		h.deps.Metrics.AddBlocksDeduplicated(int64(deduplicated))
	}
	writeJSON(w, http.StatusOK, BlocksBatchResponse{
		Stored:   stored,
		Rejected: rejected,
	})
}

func (h *Handler) syncFinalize(w http.ResponseWriter, r *http.Request) {
	var req SyncFinalizeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.FileID == "" || req.VersionID == "" || req.Path == "" {
		writeError(w, http.StatusBadRequest, errors.New("file_id, path and version_id are required"))
		return
	}

	refs := make([]domain.FileBlockRef, 0, len(req.Blocks))
	for _, b := range req.Blocks {
		refs = append(refs, domain.FileBlockRef{
			VersionID:  req.VersionID,
			BlockIndex: b.Index,
			BlockHash:  b.Hash,
			Offset:     b.OffsetBytes,
			Length:     b.LengthBytes,
		})
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].BlockIndex < refs[j].BlockIndex })

	h.logger.Info("integrity_check_start", "stage", "integrity_check_start",
		"file_id", req.FileID, "version_id", req.VersionID, "blocks", len(refs))
	integrityStart := time.Now()

	checker := integrity.NewChecker(h.deps.CAS, merkle.NewService())
	if err := checker.VerifyBlocks(r.Context(), refs); err != nil {
		if h.deps.Metrics != nil {
			h.deps.Metrics.IncIntegrityFailuresTotal()
		}
		h.logger.Warn("integrity_check_done", "stage", "integrity_check_done",
			"file_id", req.FileID, "result", "block_verify_failed", "error", err.Error())
		writeError(w, http.StatusBadRequest, err)
		return
	}
	hashes := make([]string, 0, len(refs))
	for _, ref := range refs {
		hashes = append(hashes, ref.BlockHash)
	}
	if err := checker.VerifyMerkleRoot(hashes, req.MerkleRoot); err != nil {
		if h.deps.Metrics != nil {
			h.deps.Metrics.IncIntegrityFailuresTotal()
		}
		h.logger.Warn("integrity_check_done", "stage", "integrity_check_done",
			"file_id", req.FileID, "result", "merkle_verify_failed", "error", err.Error())
		writeError(w, http.StatusBadRequest, err)
		return
	}

	h.logger.Info("integrity_check_done", "stage", "integrity_check_done",
		"file_id", req.FileID, "version_id", req.VersionID, "result", "passed",
		"elapsed_ms", time.Since(integrityStart).Milliseconds())

	now := time.Now().UTC()
	if req.CreatedAt != "" {
		if parsed, err := time.Parse(time.RFC3339, req.CreatedAt); err == nil {
			now = parsed.UTC()
		}
	}
	if err := h.deps.FileRepo.Upsert(r.Context(), domain.FileEntry{
		ID:        req.FileID,
		Path:      req.Path,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	err := h.deps.VerRepo.Create(r.Context(), domain.FileVersion{
		ID:         req.VersionID,
		FileID:     req.FileID,
		NodeID:     req.SourceNodeID,
		Parents:    req.ParentVersionIDs,
		MerkleRoot: req.MerkleRoot,
		SizeBytes:  calcVersionSize(refs),
		ChunkCount: len(refs),
		CreatedAt:  now,
	}, refs)
	if err != nil {
		writeError(w, http.StatusConflict, fmt.Errorf("apply version: %w", err))
		return
	}
	if h.deps.WatchDir != "" {
		if h.deps.Guard != nil {
			h.deps.Guard.SuppressNextChange(req.Path)
		}
		if rerr := reconstructFile(h.deps.WatchDir, req.Path, refs, h.deps.CAS); rerr != nil {
			writeError(w, http.StatusInternalServerError, fmt.Errorf("reconstruct file: %w", rerr))
			return
		}
	}
	h.logger.Info("finalize", "stage", "finalize",
		"file_id", req.FileID, "version_id", req.VersionID, "path", req.Path, "result", "applied")
	writeJSON(w, http.StatusOK, SyncFinalizeResponse{
		Applied:          true,
		ConflictDetected: false,
	})
}

func (h *Handler) conflictsList(w http.ResponseWriter, r *http.Request) {
	conflicts, err := h.deps.ConflictRepo.ListOpen(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]ConflictDTO, 0, len(conflicts))
	for _, c := range conflicts {
		dto := ConflictDTO{
			ID:              c.ID,
			FileID:          c.FileID,
			LocalVersionID:  c.LocalVersionID,
			RemoteVersionID: c.RemoteVersionID,
			DetectedAt:      c.DetectedAt.UTC().Format(time.RFC3339),
			Status:          string(c.Status),
		}
		out = append(out, dto)
	}
	writeJSON(w, http.StatusOK, ConflictsListResponse{Conflicts: out})
}

func (h *Handler) conflictsResolve(w http.ResponseWriter, r *http.Request) {
	var req ConflictResolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	h.logger.Info("conflict_resolution", "stage", "conflict_resolution",
		"conflict_id", req.ConflictID, "strategy", req.Strategy)
	resolvedVersionID, err := h.conflictResolver.Resolve(r.Context(), req.ConflictID, req.Strategy)
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		h.logger.Warn("conflict_resolution", "stage", "conflict_resolution",
			"conflict_id", req.ConflictID, "result", "failed", "error", err.Error())
		writeError(w, http.StatusBadRequest, err)
		return
	}
	h.logger.Info("conflict_resolution", "stage", "conflict_resolution",
		"conflict_id", req.ConflictID, "result", "resolved", "resolved_version_id", resolvedVersionID)
	writeJSON(w, http.StatusOK, ConflictResolveResponse{
		Status:            "resolved",
		ResolvedVersionID: resolvedVersionID,
	})
}

func (h *Handler) protocolInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"protocol_version": ProtocolVersion,
		"node_id":          h.deps.NodeID,
		"features":         "cdc,cas,merkle,delta_sync,conflict_detection,integrity_check,gzip,content_merge",
	})
}

func (h *Handler) metricsReset(w http.ResponseWriter, _ *http.Request) {
	if h.deps.Metrics != nil {
		h.deps.Metrics.Reset()
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func toVersionDTO(v domain.FileVersion) VersionDTO {
	return VersionDTO{
		ID:         v.ID,
		FileID:     v.FileID,
		NodeID:     v.NodeID,
		Parents:    v.Parents,
		MerkleRoot: v.MerkleRoot,
		CreatedAt:  v.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func contains(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}

func reconstructFile(watchDir, relPath string, refs []domain.FileBlockRef, casStore domain.CASStore) error {
	absPath := filepath.Join(watchDir, relPath)
	return atomicWriteNewFile(absPath, func(f *os.File) error {
		for _, ref := range refs {
			data, err := casStore.Get(context.Background(), ref.BlockHash)
			if err != nil {
				return err
			}
			if _, err := f.Write(data); err != nil {
				return err
			}
		}
		return nil
	})
}

func calcVersionSize(refs []domain.FileBlockRef) int64 {
	var total int64
	for _, ref := range refs {
		total += int64(ref.Length)
	}
	return total
}
