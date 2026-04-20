package versioning

import (
	"context"
	"errors"
	"time"

	"diploma/internal/domain"
	"diploma/pkg/blake3hash"

	"github.com/google/uuid"
)

type Manager struct {
	nodeID    string
	files     domain.FileRepository
	versions  domain.VersionRepository
	blocks    domain.BlockRepository
	cas       domain.CASStore
	merkle    domain.MerkleService
	idFactory domain.IDGenerator
}

func NewManager(
	nodeID string,
	files domain.FileRepository,
	versions domain.VersionRepository,
	blocks domain.BlockRepository,
	cas domain.CASStore,
	merkle domain.MerkleService,
) *Manager {
	return &Manager{
		nodeID:    nodeID,
		files:     files,
		versions:  versions,
		blocks:    blocks,
		cas:       cas,
		merkle:    merkle,
		idFactory: uuidGenerator{},
	}
}

func (m *Manager) CreateVersionFromChunks(
	ctx context.Context,
	filePath string,
	chunks []domain.Chunk,
) (domain.FileVersion, []domain.FileBlockRef, error) {
	if len(chunks) == 0 {
		return domain.FileVersion{}, nil, errors.New("chunks are empty")
	}

	now := time.Now().UTC()
	file, err := m.files.GetByPath(ctx, filePath)
	if errors.Is(err, domain.ErrNotFound) {
		file = domain.FileEntry{
			ID:        m.idFactory.NewID(),
			Path:      filePath,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := m.files.Upsert(ctx, file); err != nil {
			return domain.FileVersion{}, nil, err
		}
	} else if err != nil {
		return domain.FileVersion{}, nil, err
	} else {
		file.UpdatedAt = now
		if err := m.files.Upsert(ctx, file); err != nil {
			return domain.FileVersion{}, nil, err
		}
	}

	var parents []string
	var latestMerkleRoot string
	var latestVersion domain.FileVersion
	latest, err := m.versions.GetLatestByFileID(ctx, file.ID)
	if err == nil {
		parents = append(parents, latest.ID)
		latestMerkleRoot = latest.MerkleRoot
		latestVersion = latest
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.FileVersion{}, nil, err
	}

	refs := make([]domain.FileBlockRef, 0, len(chunks))
	hashes := make([]string, 0, len(chunks))
	var total int64
	for idx, ch := range chunks {
		hash := blake3hash.Sum256Hex(ch.Data)
		if err := m.cas.Put(ctx, hash, ch.Data); err != nil {
			return domain.FileVersion{}, nil, err
		}
		if err := m.blocks.SaveBlockMetadata(ctx, domain.Block{
			Hash:      hash,
			SizeBytes: len(ch.Data),
			CASPath:   m.cas.RelativePath(hash),
			CreatedAt: now,
		}); err != nil {
			return domain.FileVersion{}, nil, err
		}

		ref := domain.FileBlockRef{
			VersionID:  "",
			BlockIndex: idx,
			BlockHash:  hash,
			Offset:     ch.Offset,
			Length:     len(ch.Data),
		}
		refs = append(refs, ref)
		hashes = append(hashes, hash)
		total += int64(len(ch.Data))
	}

	root, err := m.merkle.Root(hashes)
	if err != nil {
		return domain.FileVersion{}, nil, err
	}

	if latestMerkleRoot == root {
		existingRefs, refErr := m.versions.ListBlockRefsByVersionID(ctx, latestVersion.ID)
		if refErr == nil {
			return latestVersion, existingRefs, nil
		}
	}

	version := domain.FileVersion{
		ID:         m.idFactory.NewID(),
		FileID:     file.ID,
		NodeID:     m.nodeID,
		Parents:    parents,
		MerkleRoot: root,
		SizeBytes:  total,
		ChunkCount: len(chunks),
		CreatedAt:  now,
	}

	for i := range refs {
		refs[i].VersionID = version.ID
	}

	if err := m.versions.Create(ctx, version, refs); err != nil {
		return domain.FileVersion{}, nil, err
	}

	return version, refs, nil
}

type uuidGenerator struct{}

func (uuidGenerator) NewID() string {
	return uuid.NewString()
}
