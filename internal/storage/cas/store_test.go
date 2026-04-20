package cas

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStorePutGetHas(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	store := New(tmpDir)

	hash := "abcdef1234567890"
	payload := []byte("hello block")

	hasBefore, err := store.Has(context.Background(), hash)
	require.NoError(t, err)
	require.False(t, hasBefore)

	require.NoError(t, store.Put(context.Background(), hash, payload))

	hasAfter, err := store.Has(context.Background(), hash)
	require.NoError(t, err)
	require.True(t, hasAfter)

	got, err := store.Get(context.Background(), hash)
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

func TestStoreIdempotentPut(t *testing.T) {
	t.Parallel()

	store := New(t.TempDir())
	hash := "abcdef1234567890"
	payload := []byte("block data")

	require.NoError(t, store.Put(context.Background(), hash, payload))
	require.NoError(t, store.Put(context.Background(), hash, payload))

	got, err := store.Get(context.Background(), hash)
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

func TestStoreGetNotFound(t *testing.T) {
	t.Parallel()

	store := New(t.TempDir())
	_, err := store.Get(context.Background(), "nonexistent")
	require.Error(t, err)
}

func TestStoreRelativePath(t *testing.T) {
	t.Parallel()

	store := New(t.TempDir())
	path := store.RelativePath("abcdef1234567890")
	require.Contains(t, path, "ab")
	require.Contains(t, path, "abcdef1234567890")
}
