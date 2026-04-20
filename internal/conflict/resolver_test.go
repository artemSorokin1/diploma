package conflict

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"diploma/internal/domain"
	"diploma/internal/storage/sqlite"

	"github.com/stretchr/testify/require"
)

func TestResolveBranch(t *testing.T) {
	t.Parallel()

	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := sqlite.NewFileRepository(db)
	now := time.Now().UTC()
	require.NoError(t, fileRepo.Upsert(context.Background(), domain.FileEntry{
		ID:        "f1",
		Path:      "docs/a.txt",
		CreatedAt: now,
		UpdatedAt: now,
	}))

	repo := sqlite.NewConflictRepository(db)
	rec := domain.ConflictRecord{
		ID:              "c1",
		FileID:          "f1",
		LocalVersionID:  "v1",
		RemoteVersionID: "v2",
		DetectedAt:      now,
		Status:          domain.ConflictStatusOpen,
	}
	require.NoError(t, repo.Create(context.Background(), rec))

	verRepo := sqlite.NewVersionRepository(db)
	blockRepo := sqlite.NewBlockRepository(db)

	resolver := NewResolver(repo, verRepo, blockRepo)
	resolvedVersionID, err := resolver.Resolve(context.Background(), "c1", StrategyBranch)
	require.NoError(t, err)
	require.NotEmpty(t, resolvedVersionID)
}

func TestResolveLocal(t *testing.T) {
	t.Parallel()
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := sqlite.NewFileRepository(db)
	now := time.Now().UTC()
	require.NoError(t, fileRepo.Upsert(context.Background(), domain.FileEntry{
		ID: "f1", Path: "docs/a.txt", CreatedAt: now, UpdatedAt: now,
	}))

	repo := sqlite.NewConflictRepository(db)
	rec := domain.ConflictRecord{
		ID: "c2", FileID: "f1", LocalVersionID: "v-local", RemoteVersionID: "v-remote",
		DetectedAt: now, Status: domain.ConflictStatusOpen,
	}
	require.NoError(t, repo.Create(context.Background(), rec))

	resolver := NewResolver(repo, nil, nil)
	resolvedVersionID, err := resolver.Resolve(context.Background(), "c2", StrategyLocal)
	require.NoError(t, err)
	require.Equal(t, "v-local", resolvedVersionID)
}

func TestResolveRemote(t *testing.T) {
	t.Parallel()
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := sqlite.NewFileRepository(db)
	now := time.Now().UTC()
	require.NoError(t, fileRepo.Upsert(context.Background(), domain.FileEntry{
		ID: "f1", Path: "docs/a.txt", CreatedAt: now, UpdatedAt: now,
	}))

	repo := sqlite.NewConflictRepository(db)
	rec := domain.ConflictRecord{
		ID: "c3", FileID: "f1", LocalVersionID: "v-local", RemoteVersionID: "v-remote",
		DetectedAt: now, Status: domain.ConflictStatusOpen,
	}
	require.NoError(t, repo.Create(context.Background(), rec))

	resolver := NewResolver(repo, nil, nil)
	resolvedVersionID, err := resolver.Resolve(context.Background(), "c3", StrategyRemote)
	require.NoError(t, err)
	require.Equal(t, "v-remote", resolvedVersionID)
}

func TestResolveAutoWithoutCommonBase(t *testing.T) {
	t.Parallel()
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	fileRepo := sqlite.NewFileRepository(db)
	now := time.Now().UTC()
	require.NoError(t, fileRepo.Upsert(context.Background(), domain.FileEntry{
		ID: "f1", Path: "docs/a.txt", CreatedAt: now, UpdatedAt: now,
	}))

	repo := sqlite.NewConflictRepository(db)
	rec := domain.ConflictRecord{
		ID: "c4", FileID: "f1", LocalVersionID: "v-local", RemoteVersionID: "v-remote",
		DetectedAt: now, Status: domain.ConflictStatusOpen,
	}
	require.NoError(t, repo.Create(context.Background(), rec))

	verRepo := sqlite.NewVersionRepository(db)
	resolver := NewResolver(repo, verRepo, nil)
	resolvedVersionID, err := resolver.Resolve(context.Background(), "c4", StrategyAutoResolve)
	require.NoError(t, err)
	require.Contains(t, resolvedVersionID, "branch-")
}

func TestSupportedStrategies(t *testing.T) {
	strategies := SupportedStrategies()
	require.Len(t, strategies, 5)
	require.Contains(t, strategies, StrategyBranch)
	require.Contains(t, strategies, StrategyLocal)
	require.Contains(t, strategies, StrategyRemote)
	require.Contains(t, strategies, StrategyMerge)
	require.Contains(t, strategies, StrategyAutoResolve)
}
