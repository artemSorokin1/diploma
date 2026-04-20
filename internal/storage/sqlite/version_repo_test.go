package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"diploma/internal/domain"

	"github.com/stretchr/testify/require"
)

func TestVersionRepositoryCreateAndQuery(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := NewFileRepository(db)
	verRepo := NewVersionRepository(db)

	now := time.Now().UTC()
	file := domain.FileEntry{ID: "f1", Path: "a.txt", CreatedAt: now, UpdatedAt: now}
	require.NoError(t, fileRepo.Upsert(context.Background(), file))

	blockRepo := NewBlockRepository(db)
	require.NoError(t, blockRepo.SaveBlockMetadata(context.Background(), domain.Block{
		Hash: "h1", SizeBytes: 10, CASPath: "h1/h1", CreatedAt: now,
	}))

	v1 := domain.FileVersion{
		ID: "v1", FileID: "f1", NodeID: "n1",
		MerkleRoot: "root1", SizeBytes: 10, ChunkCount: 1, CreatedAt: now,
	}
	refs := []domain.FileBlockRef{
		{VersionID: "v1", BlockIndex: 0, BlockHash: "h1", Offset: 0, Length: 10},
	}
	require.NoError(t, verRepo.Create(context.Background(), v1, refs))

	latest, err := verRepo.GetLatestByFileID(context.Background(), "f1")
	require.NoError(t, err)
	require.Equal(t, "v1", latest.ID)

	gotRefs, err := verRepo.ListBlockRefsByVersionID(context.Background(), "v1")
	require.NoError(t, err)
	require.Len(t, gotRefs, 1)
	require.Equal(t, "h1", gotRefs[0].BlockHash)

	versions, err := verRepo.ListByFileID(context.Background(), "f1")
	require.NoError(t, err)
	require.Len(t, versions, 1)
}

func TestVersionRepositoryGetLatestNotFound(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	verRepo := NewVersionRepository(db)
	_, err = verRepo.GetLatestByFileID(context.Background(), "nonexistent")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestVersionRepositoryWithParents(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := NewFileRepository(db)
	verRepo := NewVersionRepository(db)
	blockRepo := NewBlockRepository(db)

	now := time.Now().UTC()
	require.NoError(t, fileRepo.Upsert(context.Background(), domain.FileEntry{
		ID: "f1", Path: "a.txt", CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, blockRepo.SaveBlockMetadata(context.Background(), domain.Block{
		Hash: "h1", SizeBytes: 5, CASPath: "h1/h1", CreatedAt: now,
	}))

	require.NoError(t, verRepo.Create(context.Background(), domain.FileVersion{
		ID: "v1", FileID: "f1", NodeID: "n1",
		MerkleRoot: "r1", SizeBytes: 5, ChunkCount: 1, CreatedAt: now,
	}, []domain.FileBlockRef{
		{VersionID: "v1", BlockIndex: 0, BlockHash: "h1", Offset: 0, Length: 5},
	}))

	require.NoError(t, verRepo.Create(context.Background(), domain.FileVersion{
		ID: "v2", FileID: "f1", NodeID: "n1", Parents: []string{"v1"},
		MerkleRoot: "r2", SizeBytes: 5, ChunkCount: 1,
		CreatedAt: now.Add(time.Second),
	}, []domain.FileBlockRef{
		{VersionID: "v2", BlockIndex: 0, BlockHash: "h1", Offset: 0, Length: 5},
	}))

	latest, err := verRepo.GetLatestByFileID(context.Background(), "f1")
	require.NoError(t, err)
	require.Equal(t, "v2", latest.ID)
	require.Equal(t, []string{"v1"}, latest.Parents)
}
