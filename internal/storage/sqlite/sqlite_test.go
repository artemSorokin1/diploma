package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"diploma/internal/domain"

	"github.com/stretchr/testify/require"
)

func TestSyncSessionRepo_CreateAndFinish(t *testing.T) {
	t.Parallel()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer db.Close()

	peerRepo := NewPeerRepository(db)
	require.NoError(t, peerRepo.Upsert(context.Background(), domain.Peer{
		ID: "p1", BaseURL: "http://localhost:8082", Active: true,
	}))

	repo := NewSyncSessionRepository(db)
	now := time.Now().UTC()
	sess := domain.SyncSession{
		ID: "s1", PeerID: "p1", Direction: domain.SyncDirectionPush,
		Status: domain.SyncStatusRunning, StartedAt: now,
	}
	require.NoError(t, repo.Create(context.Background(), sess))

	finished := now.Add(5 * time.Second)
	sess.FinishedAt = &finished
	sess.Status = domain.SyncStatusSuccess
	sess.BytesSent = 1000
	sess.BlocksSent = 10
	require.NoError(t, repo.Finish(context.Background(), sess))
}

func TestPeerRepo_UpsertAndList(t *testing.T) {
	t.Parallel()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer db.Close()

	repo := NewPeerRepository(db)
	require.NoError(t, repo.Upsert(context.Background(), domain.Peer{
		ID: "p1", BaseURL: "http://localhost:8082", Active: true,
	}))
	require.NoError(t, repo.Upsert(context.Background(), domain.Peer{
		ID: "p2", BaseURL: "http://localhost:8083", Active: false,
	}))

	active, err := repo.ListActive(context.Background())
	require.NoError(t, err)
	require.Len(t, active, 1)
	require.Equal(t, "p1", active[0].ID)
}

func TestBlockRepo_SaveAndGet(t *testing.T) {
	t.Parallel()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer db.Close()

	repo := NewBlockRepository(db)
	now := time.Now().UTC()
	block := domain.Block{Hash: "h1", SizeBytes: 100, CASPath: "h1/path", CreatedAt: now}
	require.NoError(t, repo.SaveBlockMetadata(context.Background(), block))

	has, err := repo.HasBlock(context.Background(), "h1")
	require.NoError(t, err)
	require.True(t, has)

	has, err = repo.HasBlock(context.Background(), "nonexistent")
	require.NoError(t, err)
	require.False(t, has)

	got, err := repo.GetBlock(context.Background(), "h1")
	require.NoError(t, err)
	require.Equal(t, "h1", got.Hash)
	require.Equal(t, 100, got.SizeBytes)

	_, err = repo.GetBlock(context.Background(), "nonexistent")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestConflictRepo_CreateListResolve(t *testing.T) {
	t.Parallel()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer db.Close()

	fileRepo := NewFileRepository(db)
	now := time.Now().UTC()
	require.NoError(t, fileRepo.Upsert(context.Background(), domain.FileEntry{
		ID: "f1", Path: "test.txt", CreatedAt: now, UpdatedAt: now,
	}))

	repo := NewConflictRepository(db)
	rec := domain.ConflictRecord{
		ID: "c1", FileID: "f1", LocalVersionID: "v1", RemoteVersionID: "v2",
		DetectedAt: now, Status: domain.ConflictStatusOpen,
	}
	require.NoError(t, repo.Create(context.Background(), rec))

	open, err := repo.ListOpen(context.Background())
	require.NoError(t, err)
	require.Len(t, open, 1)

	resolved := "resolved-v1"
	require.NoError(t, repo.Resolve(context.Background(), "c1", "branch", &resolved))

	open, err = repo.ListOpen(context.Background())
	require.NoError(t, err)
	require.Len(t, open, 0)

	err = repo.Resolve(context.Background(), "nonexistent", "branch", &resolved)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestDB_OpenAndClose(t *testing.T) {
	t.Parallel()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	require.NotNil(t, db.Conn())
	require.NoError(t, db.Close())
}

func TestPeerRepo_UpsertUpdate(t *testing.T) {
	t.Parallel()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer db.Close()

	repo := NewPeerRepository(db)
	require.NoError(t, repo.Upsert(context.Background(), domain.Peer{
		ID: "p1", BaseURL: "http://old:8082", Active: true,
	}))
	require.NoError(t, repo.Upsert(context.Background(), domain.Peer{
		ID: "p1", BaseURL: "http://new:8082", Active: true,
	}))

	active, err := repo.ListActive(context.Background())
	require.NoError(t, err)
	require.Len(t, active, 1)
	require.Equal(t, "http://new:8082", active[0].BaseURL)
}

func TestBlockRepo_Dedup(t *testing.T) {
	t.Parallel()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "db.sqlite"))
	require.NoError(t, err)
	defer db.Close()

	repo := NewBlockRepository(db)
	now := time.Now().UTC()
	block := domain.Block{Hash: "h1", SizeBytes: 100, CASPath: "p1", CreatedAt: now}
	require.NoError(t, repo.SaveBlockMetadata(context.Background(), block))
	require.NoError(t, repo.SaveBlockMetadata(context.Background(), block))

	has, err := repo.HasBlock(context.Background(), "h1")
	require.NoError(t, err)
	require.True(t, has)
}
