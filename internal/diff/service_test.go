package diff

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"diploma/internal/domain"
	"diploma/internal/storage/sqlite"

	"github.com/stretchr/testify/require"
)

func TestMissingBlocks(t *testing.T) {
	t.Parallel()

	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	blocks := sqlite.NewBlockRepository(db)
	now := time.Now().UTC()
	require.NoError(t, blocks.SaveBlockMetadata(context.Background(), domain.Block{
		Hash:      "h1",
		SizeBytes: 4,
		CASPath:   "h1",
		CreatedAt: now,
	}))

	svc := NewService(blocks)
	missing, err := svc.MissingHashes(context.Background(), []string{"h1", "h2", "h3"})
	require.NoError(t, err)
	require.Equal(t, []string{"h2", "h3"}, missing)
}

func TestMissingHashes_AllPresent(t *testing.T) {
	t.Parallel()

	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	blocks := sqlite.NewBlockRepository(db)
	now := time.Now().UTC()
	for _, h := range []string{"h1", "h2", "h3"} {
		require.NoError(t, blocks.SaveBlockMetadata(context.Background(), domain.Block{
			Hash: h, SizeBytes: 4, CASPath: h, CreatedAt: now,
		}))
	}

	svc := NewService(blocks)
	missing, err := svc.MissingHashes(context.Background(), []string{"h1", "h2", "h3"})
	require.NoError(t, err)
	require.Empty(t, missing)
}

func TestMissingHashes_AllMissing(t *testing.T) {
	t.Parallel()

	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	blocks := sqlite.NewBlockRepository(db)
	svc := NewService(blocks)
	missing, err := svc.MissingHashes(context.Background(), []string{"a", "b", "c"})
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b", "c"}, missing)
}

func TestMissingHashes_Empty(t *testing.T) {
	t.Parallel()

	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	blocks := sqlite.NewBlockRepository(db)
	svc := NewService(blocks)
	missing, err := svc.MissingHashes(context.Background(), []string{})
	require.NoError(t, err)
	require.Empty(t, missing)
}

func TestMissingBlocks_ViaRefs(t *testing.T) {
	t.Parallel()

	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	blocks := sqlite.NewBlockRepository(db)
	now := time.Now().UTC()
	require.NoError(t, blocks.SaveBlockMetadata(context.Background(), domain.Block{
		Hash: "existing", SizeBytes: 10, CASPath: "existing", CreatedAt: now,
	}))

	svc := NewService(blocks)
	refs := []domain.FileBlockRef{
		{BlockHash: "existing", BlockIndex: 0},
		{BlockHash: "new1", BlockIndex: 1},
		{BlockHash: "new2", BlockIndex: 2},
	}
	missing, err := svc.MissingBlocks(context.Background(), refs)
	require.NoError(t, err)
	require.Equal(t, []string{"new1", "new2"}, missing)
}
