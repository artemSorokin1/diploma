package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"diploma/internal/domain"

	"github.com/stretchr/testify/require"
)

func TestFileRepositoryUpsertGetAndList(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(context.Background(), dbPath)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	repo := NewFileRepository(db)
	now := time.Now().UTC()
	input := domain.FileEntry{
		ID:        "f1",
		Path:      "notes/a.txt",
		Deleted:   false,
		CreatedAt: now,
		UpdatedAt: now,
	}

	require.NoError(t, repo.Upsert(context.Background(), input))

	got, err := repo.GetByPath(context.Background(), "notes/a.txt")
	require.NoError(t, err)
	require.Equal(t, input.ID, got.ID)
	require.Equal(t, input.Path, got.Path)
	require.False(t, got.Deleted)

	all, err := repo.List(context.Background())
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.Equal(t, "notes/a.txt", all[0].Path)
}
