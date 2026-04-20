package syncer

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"diploma/internal/chunker"
	"diploma/internal/domain"
	"diploma/internal/metrics"
	"diploma/internal/transport/httpapi"
)

const (
	DefaultConcurrency = 4
	DefaultRetries     = 2
	RetryBaseDelay     = 500 * time.Millisecond
)

type VersionCreator interface {
	CreateVersionFromChunks(ctx context.Context, filePath string, chunks []domain.Chunk) (domain.FileVersion, []domain.FileBlockRef, error)
}

type Coordinator struct {
	watchDir     string
	chunker      domain.Chunker
	versioning   VersionCreator
	peers        domain.PeerRepository
	cas          domain.CASStore
	syncSessions domain.SyncSessionRepository
	peerClient   *PeerClient
	logger       *slog.Logger
	metrics      *metrics.Collector

	suppressMu  sync.Mutex
	suppressSet map[string]time.Time
}

func NewCoordinator(
	watchDir string,
	chunker *chunker.CDC,
	versioning VersionCreator,
	peers domain.PeerRepository,
	cas domain.CASStore,
	syncSessions domain.SyncSessionRepository,
	peerClient *PeerClient,
	logger *slog.Logger,
	collector *metrics.Collector,
) *Coordinator {
	return &Coordinator{
		watchDir:     watchDir,
		chunker:      chunker,
		versioning:   versioning,
		peers:        peers,
		cas:          cas,
		syncSessions: syncSessions,
		peerClient:   peerClient,
		logger:       logger,
		metrics:      collector,
		suppressSet:  make(map[string]time.Time),
	}
}

func (c *Coordinator) SuppressNextChange(relPath string) {
	c.suppressMu.Lock()
	c.suppressSet[relPath] = time.Now()
	c.suppressMu.Unlock()
}

func (c *Coordinator) isSuppressed(relPath string) bool {
	c.suppressMu.Lock()
	defer c.suppressMu.Unlock()
	t, ok := c.suppressSet[relPath]
	if !ok {
		return false
	}
	delete(c.suppressSet, relPath)
	return time.Since(t) < 10*time.Second
}

func (c *Coordinator) OnLocalFileChanged(ctx context.Context, relativePath string) error {
	if c.isSuppressed(relativePath) {
		c.logger.Debug("skipping suppressed file event", "path", relativePath)
		return nil
	}

	c.logger.Info("file_change_detected", "stage", "file_change_detected", "path", relativePath)

	started := time.Now()
	if c.metrics != nil {
		c.metrics.IncSyncSessionsTotal()
	}

	absPath := filepath.Join(c.watchDir, relativePath)
	info, err := os.Stat(absPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		c.logger.Error("error_handling", "stage", "error_handling", "op", "stat_file", "path", relativePath, "error", err)
		return err
	}
	if info.IsDir() {
		return nil
	}

	payload, err := os.ReadFile(absPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		c.logger.Error("error_handling", "stage", "error_handling", "op", "read_file", "path", relativePath, "error", err)
		return err
	}

	c.logger.Info("chunking_start", "stage", "chunking_start", "path", relativePath, "size_bytes", len(payload))
	chunkStart := time.Now()
	chunks, err := c.chunker.Chunk(ctx, payload)
	if err != nil {
		c.logger.Error("error_handling", "stage", "error_handling", "op", "chunking", "error", err)
		return err
	}
	c.logger.Info("chunking_done", "stage", "chunking_done", "path", relativePath, "chunks", len(chunks), "elapsed_ms", time.Since(chunkStart).Milliseconds())
	if len(chunks) == 0 {
		return nil
	}

	c.logger.Info("block_hashing", "stage", "block_hashing", "path", relativePath, "chunk_count", len(chunks))

	c.logger.Debug("version_creating", "path", relativePath)
	version, refs, err := c.versioning.CreateVersionFromChunks(ctx, relativePath, chunks)
	if err != nil {
		c.logger.Error("error_handling", "stage", "error_handling", "op", "create_version", "error", err)
		return err
	}
	c.logger.Info("version_created", "stage", "version_created",
		"path", relativePath, "version_id", version.ID,
		"merkle_root", version.MerkleRoot, "size_bytes", version.SizeBytes,
		"chunk_count", version.ChunkCount)

	peers, err := c.peers.ListActive(ctx)
	if err != nil {
		c.logger.Error("error_handling", "stage", "error_handling", "op", "list_peers", "error", err)
		return err
	}
	for _, p := range peers {
		sess := domain.SyncSession{
			ID:        version.ID + "-" + p.ID,
			PeerID:    p.ID,
			Direction: domain.SyncDirectionPush,
			Status:    domain.SyncStatusRunning,
			StartedAt: time.Now().UTC(),
		}
		if c.syncSessions != nil {
			_ = c.syncSessions.Create(ctx, sess)
		}

		var syncErr error
		for attempt := 0; attempt <= DefaultRetries; attempt++ {
			if attempt > 0 {
				delay := RetryBaseDelay * time.Duration(1<<(attempt-1))
				c.logger.Warn("retry", "stage", "retry", "peer", p.BaseURL, "attempt", attempt, "delay_ms", delay.Milliseconds())
				if c.metrics != nil {
					c.metrics.IncRetriesTotal()
				}
				time.Sleep(delay)
			}
			syncErr = c.syncToPeer(ctx, p, version, refs, relativePath, &sess)
			if syncErr == nil {
				break
			}
		}
		if syncErr != nil {
			c.logger.Warn("sync to peer failed", "stage", "error_handling", "peer", p.BaseURL, "error", syncErr)
			c.finishSession(ctx, &sess, domain.SyncStatusFailed, syncErr.Error())
			continue
		}
		c.finishSession(ctx, &sess, domain.SyncStatusSuccess, "")
	}

	elapsed := time.Since(started).Milliseconds()
	if c.metrics != nil {
		c.metrics.ObserveSyncDurationMS(elapsed)
	}

	c.logger.Info("local file change processed",
		"path", relativePath,
		"version_id", version.ID,
		"chunks", len(refs),
		"elapsed_ms", elapsed,
	)
	return nil
}

func (c *Coordinator) syncToPeer(
	ctx context.Context,
	p domain.Peer,
	version domain.FileVersion,
	refs []domain.FileBlockRef,
	relativePath string,
	sess *domain.SyncSession,
) error {
	c.logger.Info("sync_announce", "stage", "sync_announce",
		"peer", p.BaseURL, "version_id", version.ID, "file_id", version.FileID)

	announceResp, err := c.peerClient.Announce(ctx, p.BaseURL, httpapi.SyncAnnounceRequest{
		FromNodeID:       version.NodeID,
		FileID:           version.FileID,
		Path:             relativePath,
		VersionID:        version.ID,
		ParentVersionIDs: version.Parents,
		MerkleRoot:       version.MerkleRoot,
		SizeBytes:        version.SizeBytes,
		ChunkCount:       version.ChunkCount,
		CreatedAt:        version.CreatedAt.Format(time.RFC3339),
	})
	if err != nil {
		return err
	}
	if !announceResp.NeedDiff {
		c.logger.Info("sync_announce", "stage", "sync_announce", "peer", p.BaseURL, "result", "no_diff_needed")
		return nil
	}

	hashes := make([]string, 0, len(refs))
	refByHash := make(map[string]domain.FileBlockRef, len(refs))
	for _, ref := range refs {
		hashes = append(hashes, ref.BlockHash)
		refByHash[ref.BlockHash] = ref
	}

	c.logger.Info("diff_request", "stage", "diff_request", "peer", p.BaseURL, "total_blocks", len(hashes))
	diffResp, err := c.peerClient.Diff(ctx, p.BaseURL, httpapi.SyncDiffRequest{
		FileID:      version.FileID,
		VersionID:   version.ID,
		BlockHashes: hashes,
	})
	if err != nil {
		return err
	}
	c.logger.Info("diff_response", "stage", "diff_response",
		"peer", p.BaseURL, "missing", len(diffResp.MissingHashes),
		"already_have", diffResp.AlreadyHaveCount)

	c.logger.Info("block_transfer_start", "stage", "block_transfer_start",
		"peer", p.BaseURL, "blocks_to_send", len(diffResp.MissingHashes))
	transferStart := time.Now()

	const batchSize = 100
	var allBlocks []httpapi.BlockPayloadDTO
	var sentBytes int64
	for _, missingHash := range diffResp.MissingHashes {
		ref, ok := refByHash[missingHash]
		if !ok {
			continue
		}
		raw, err := c.cas.Get(ctx, missingHash)
		if err != nil {
			c.logger.Warn("local block read failed", "hash", missingHash, "error", err)
			continue
		}
		allBlocks = append(allBlocks, httpapi.BlockPayloadDTO{
			Hash:      missingHash,
			DataB64:   base64.StdEncoding.EncodeToString(raw),
			SizeBytes: ref.Length,
		})
		sentBytes += int64(ref.Length)
	}

	type batchResult struct {
		err error
		idx int
	}

	batches := make([]httpapi.BlocksBatchRequest, 0)
	for i := 0; i < len(allBlocks); i += batchSize {
		end := i + batchSize
		if end > len(allBlocks) {
			end = len(allBlocks)
		}
		batches = append(batches, httpapi.BlocksBatchRequest{Blocks: allBlocks[i:end]})
	}

	sem := make(chan struct{}, DefaultConcurrency)
	results := make(chan batchResult, len(batches))
	var wg sync.WaitGroup
	for i, batch := range batches {
		wg.Add(1)
		go func(idx int, b httpapi.BlocksBatchRequest) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			_, bErr := c.peerClient.PutBlocksBatch(ctx, p.BaseURL, b)
			results <- batchResult{err: bErr, idx: idx}
		}(i, batch)
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	for res := range results {
		if res.err != nil {
			return res.err
		}
	}

	c.logger.Info("block_transfer_done", "stage", "block_transfer_done",
		"peer", p.BaseURL, "blocks_sent", len(allBlocks),
		"bytes_sent", sentBytes, "elapsed_ms", time.Since(transferStart).Milliseconds())

	finalRefs := make([]httpapi.VersionBlockRefDTO, 0, len(refs))
	for _, ref := range refs {
		finalRefs = append(finalRefs, httpapi.VersionBlockRefDTO{
			Index:       ref.BlockIndex,
			Hash:        ref.BlockHash,
			OffsetBytes: ref.Offset,
			LengthBytes: ref.Length,
		})
	}

	c.logger.Info("finalize", "stage", "finalize", "peer", p.BaseURL, "version_id", version.ID)
	if _, err := c.peerClient.Finalize(ctx, p.BaseURL, httpapi.SyncFinalizeRequest{
		FileID:           version.FileID,
		Path:             relativePath,
		VersionID:        version.ID,
		ParentVersionIDs: version.Parents,
		MerkleRoot:       version.MerkleRoot,
		Blocks:           finalRefs,
		SourceNodeID:     version.NodeID,
		CreatedAt:        version.CreatedAt.Format(time.RFC3339),
	}); err != nil {
		return err
	}

	if c.metrics != nil {
		c.metrics.AddBytesSent(sentBytes)
	}
	sess.BytesSent = sentBytes
	sess.BlocksSent = len(allBlocks)
	return nil
}

func (c *Coordinator) finishSession(ctx context.Context, sess *domain.SyncSession, status domain.SyncStatus, errText string) {
	now := time.Now().UTC()
	sess.FinishedAt = &now
	sess.Status = status
	sess.ErrorText = errText
	if c.syncSessions != nil {
		_ = c.syncSessions.Finish(ctx, *sess)
	}
}
