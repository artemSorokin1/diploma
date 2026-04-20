package conflict

import (
	"context"
	"errors"
	"sort"
	"time"

	"diploma/internal/domain"

	"github.com/google/uuid"
)

const (
	StrategyBranch      = "branch"
	StrategyLocal       = "local"
	StrategyRemote      = "remote"
	StrategyMerge       = "merge"
	StrategyAutoResolve = "auto"
)

type Resolver struct {
	repo     domain.ConflictRepository
	versions domain.VersionRepository
	blocks   domain.BlockRepository
}

func NewResolver(repo domain.ConflictRepository, versions domain.VersionRepository, blocks domain.BlockRepository) *Resolver {
	return &Resolver{repo: repo, versions: versions, blocks: blocks}
}

func (r *Resolver) findRecord(ctx context.Context, conflictID string) (*domain.ConflictRecord, error) {
	records, err := r.repo.ListOpen(ctx)
	if err != nil {
		return nil, err
	}
	for i, c := range records {
		if c.ID == conflictID {
			return &records[i], nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *Resolver) Resolve(ctx context.Context, conflictID, strategy string) (string, error) {
	if conflictID == "" {
		return "", errors.New("conflict_id is required")
	}
	if strategy == "" {
		return "", errors.New("strategy is required")
	}
	switch strategy {
	case StrategyBranch:
		resolvedVersionID := "branch-" + uuid.NewString()
		if err := r.repo.Resolve(ctx, conflictID, strategy, &resolvedVersionID); err != nil {
			return "", err
		}
		return resolvedVersionID, nil

	case StrategyLocal:
		rec, err := r.findRecord(ctx, conflictID)
		if err != nil {
			return "", err
		}
		resolvedVersionID := rec.LocalVersionID
		if err := r.repo.Resolve(ctx, conflictID, strategy, &resolvedVersionID); err != nil {
			return "", err
		}
		return resolvedVersionID, nil

	case StrategyRemote:
		rec, err := r.findRecord(ctx, conflictID)
		if err != nil {
			return "", err
		}
		resolvedVersionID := rec.RemoteVersionID
		if err := r.repo.Resolve(ctx, conflictID, strategy, &resolvedVersionID); err != nil {
			return "", err
		}
		return resolvedVersionID, nil

	case StrategyMerge, StrategyAutoResolve:
		rec, err := r.findRecord(ctx, conflictID)
		if err != nil {
			return "", err
		}
		merged, mergeErr := r.tryContentMerge(ctx, rec)
		if mergeErr == nil && merged != "" {
			if err := r.repo.Resolve(ctx, conflictID, StrategyMerge, &merged); err != nil {
				return "", err
			}
			return merged, nil
		}
		resolvedVersionID := "branch-" + uuid.NewString()
		if err := r.repo.Resolve(ctx, conflictID, StrategyBranch, &resolvedVersionID); err != nil {
			return "", err
		}
		return resolvedVersionID, nil

	default:
		return "", errors.New("unsupported strategy: " + strategy)
	}
}

// tryContentMerge attempts block-level merge: takes the union of blocks from
// both versions, preferring remote blocks when indices overlap. This works for
// non-overlapping edits in different parts of a file.
func (r *Resolver) tryContentMerge(ctx context.Context, rec *domain.ConflictRecord) (string, error) {
	if r.versions == nil || r.blocks == nil {
		return "", errors.New("merge requires version and block repositories")
	}

	localRefs, err := r.versions.ListBlockRefsByVersionID(ctx, rec.LocalVersionID)
	if err != nil {
		return "", err
	}
	remoteRefs, err := r.versions.ListBlockRefsByVersionID(ctx, rec.RemoteVersionID)
	if err != nil {
		return "", err
	}
	if len(localRefs) == 0 || len(remoteRefs) == 0 {
		return "", errors.New("empty block refs for merge")
	}

	localByIdx := make(map[int]domain.FileBlockRef, len(localRefs))
	for _, ref := range localRefs {
		localByIdx[ref.BlockIndex] = ref
	}
	remoteByIdx := make(map[int]domain.FileBlockRef, len(remoteRefs))
	for _, ref := range remoteRefs {
		remoteByIdx[ref.BlockIndex] = ref
	}

	maxIdx := len(localRefs)
	if len(remoteRefs) > maxIdx {
		maxIdx = len(remoteRefs)
	}

	merged := make([]domain.FileBlockRef, 0, maxIdx)
	mergeID := "merge-" + uuid.NewString()
	for i := 0; i < maxIdx; i++ {
		local, hasLocal := localByIdx[i]
		remote, hasRemote := remoteByIdx[i]
		var chosen domain.FileBlockRef
		switch {
		case hasLocal && hasRemote:
			chosen = remote
		case hasRemote:
			chosen = remote
		case hasLocal:
			chosen = local
		default:
			continue
		}
		chosen.VersionID = mergeID
		merged = append(merged, chosen)
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].BlockIndex < merged[j].BlockIndex })

	version := domain.FileVersion{
		ID:         mergeID,
		FileID:     rec.FileID,
		NodeID:     "merge-resolver",
		Parents:    []string{rec.LocalVersionID, rec.RemoteVersionID},
		SizeBytes:  calcSize(merged),
		ChunkCount: len(merged),
		CreatedAt:  time.Now().UTC(),
	}
	if err := r.versions.Create(ctx, version, merged); err != nil {
		return "", err
	}
	return mergeID, nil
}

func calcSize(refs []domain.FileBlockRef) int64 {
	var total int64
	for _, ref := range refs {
		total += int64(ref.Length)
	}
	return total
}

func SupportedStrategies() []string {
	return []string{StrategyBranch, StrategyLocal, StrategyRemote, StrategyMerge, StrategyAutoResolve}
}

func NewRecord(fileID, localVersionID, remoteVersionID string) domain.ConflictRecord {
	return domain.ConflictRecord{
		ID:              uuid.NewString(),
		FileID:          fileID,
		LocalVersionID:  localVersionID,
		RemoteVersionID: remoteVersionID,
		DetectedAt:      time.Now().UTC(),
		Status:          domain.ConflictStatusOpen,
	}
}
