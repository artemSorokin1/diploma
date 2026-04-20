package versioning

import (
	"context"
	"path/filepath"
	"testing"

	"diploma/internal/chunker"
	"diploma/internal/merkle"
	"diploma/internal/storage/cas"
	"diploma/internal/storage/sqlite"

	"github.com/stretchr/testify/require"
)

func TestCreateVersionFromChunks(t *testing.T) {
	t.Parallel()

	workdir := t.TempDir()
	db, err := sqlite.Open(context.Background(), filepath.Join(workdir, "sdsync.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := sqlite.NewFileRepository(db)
	versionRepo := sqlite.NewVersionRepository(db)
	blockRepo := sqlite.NewBlockRepository(db)
	casStore := cas.New(filepath.Join(workdir, "cas"))
	merkleSvc := merkle.NewService()

	c, err := chunker.New(32, 64, 128)
	require.NoError(t, err)
	chunks, err := c.Chunk(context.Background(), []byte("hello hello hello hello hello hello hello hello"))
	require.NoError(t, err)
	require.NotEmpty(t, chunks)

	mgr := NewManager("node-test", fileRepo, versionRepo, blockRepo, casStore, merkleSvc)
	version, refs, err := mgr.CreateVersionFromChunks(context.Background(), "docs/file.txt", chunks)
	require.NoError(t, err)
	require.Equal(t, "node-test", version.NodeID)
	require.NotEmpty(t, version.ID)
	require.NotEmpty(t, version.FileID)
	require.NotEmpty(t, version.MerkleRoot)
	require.Equal(t, len(chunks), version.ChunkCount)
	require.Len(t, refs, len(chunks))

	latest, err := versionRepo.GetLatestByFileID(context.Background(), version.FileID)
	require.NoError(t, err)
	require.Equal(t, version.ID, latest.ID)

	for _, ref := range refs {
		ok, err := blockRepo.HasBlock(context.Background(), ref.BlockHash)
		require.NoError(t, err)
		require.True(t, ok)

		ok, err = casStore.Has(context.Background(), ref.BlockHash)
		require.NoError(t, err)
		require.True(t, ok)
	}
}

func TestCreateVersionFromChunksDedup(t *testing.T) {
	t.Parallel()

	workdir := t.TempDir()
	db, err := sqlite.Open(context.Background(), filepath.Join(workdir, "sdsync.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := sqlite.NewFileRepository(db)
	versionRepo := sqlite.NewVersionRepository(db)
	blockRepo := sqlite.NewBlockRepository(db)
	casStore := cas.New(filepath.Join(workdir, "cas"))
	merkleSvc := merkle.NewService()

	c, err := chunker.New(32, 64, 128)
	require.NoError(t, err)

	payload := []byte("dedup test payload with enough data to chunk properly for testing")
	chunks, err := c.Chunk(context.Background(), payload)
	require.NoError(t, err)

	mgr := NewManager("node-test", fileRepo, versionRepo, blockRepo, casStore, merkleSvc)

	v1, refs1, err := mgr.CreateVersionFromChunks(context.Background(), "dedup.txt", chunks)
	require.NoError(t, err)

	chunks2, err := c.Chunk(context.Background(), payload)
	require.NoError(t, err)
	v2, refs2, err := mgr.CreateVersionFromChunks(context.Background(), "dedup.txt", chunks2)
	require.NoError(t, err)

	require.Equal(t, v1.ID, v2.ID, "same content must return same version")
	require.Equal(t, v1.MerkleRoot, v2.MerkleRoot)
	require.Len(t, refs2, len(refs1))

	versions, err := versionRepo.ListByFileID(context.Background(), v1.FileID)
	require.NoError(t, err)
	require.Len(t, versions, 1, "only one version should exist for unchanged content")
}

func TestCreateVersionDifferentContentCreatesNewVersion(t *testing.T) {
	t.Parallel()

	workdir := t.TempDir()
	db, err := sqlite.Open(context.Background(), filepath.Join(workdir, "sdsync.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := sqlite.NewFileRepository(db)
	versionRepo := sqlite.NewVersionRepository(db)
	blockRepo := sqlite.NewBlockRepository(db)
	casStore := cas.New(filepath.Join(workdir, "cas"))
	merkleSvc := merkle.NewService()

	c, err := chunker.New(32, 64, 128)
	require.NoError(t, err)

	mgr := NewManager("node-test", fileRepo, versionRepo, blockRepo, casStore, merkleSvc)

	chunks1, err := c.Chunk(context.Background(), []byte("content version one with enough padding for chunking"))
	require.NoError(t, err)
	v1, _, err := mgr.CreateVersionFromChunks(context.Background(), "changed.txt", chunks1)
	require.NoError(t, err)

	chunks2, err := c.Chunk(context.Background(), []byte("content version two with different padding for chunking"))
	require.NoError(t, err)
	v2, _, err := mgr.CreateVersionFromChunks(context.Background(), "changed.txt", chunks2)
	require.NoError(t, err)

	require.NotEqual(t, v1.ID, v2.ID, "different content must create new version")
	require.Contains(t, v2.Parents, v1.ID)
}
