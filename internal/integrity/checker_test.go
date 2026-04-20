package integrity

import (
	"context"
	"path/filepath"
	"testing"

	"diploma/internal/domain"
	"diploma/internal/merkle"
	"diploma/internal/storage/cas"
	"diploma/pkg/blake3hash"

	"github.com/stretchr/testify/require"
)

func TestVerifyBlocksAndMerkleRoot(t *testing.T) {
	t.Parallel()

	casStore := cas.New(filepath.Join(t.TempDir(), "cas"))
	merkleSvc := merkle.NewService()
	checker := NewChecker(casStore, merkleSvc)

	data1 := []byte("block-one")
	data2 := []byte("block-two")
	h1 := blake3hash.Sum256Hex(data1)
	h2 := blake3hash.Sum256Hex(data2)
	require.NoError(t, casStore.Put(context.Background(), h1, data1))
	require.NoError(t, casStore.Put(context.Background(), h2, data2))

	refs := []domain.FileBlockRef{
		{VersionID: "v1", BlockIndex: 0, BlockHash: h1, Offset: 0, Length: len(data1)},
		{VersionID: "v1", BlockIndex: 1, BlockHash: h2, Offset: int64(len(data1)), Length: len(data2)},
	}
	require.NoError(t, checker.VerifyBlocks(context.Background(), refs))

	root, err := merkleSvc.Root([]string{h1, h2})
	require.NoError(t, err)
	require.NoError(t, checker.VerifyMerkleRoot([]string{h1, h2}, root))
}

func TestVerifyBlocksDetectsCorruption(t *testing.T) {
	t.Parallel()

	casStore := cas.New(filepath.Join(t.TempDir(), "cas"))
	checker := NewChecker(casStore, merkle.NewService())

	original := []byte("block-original")
	hash := blake3hash.Sum256Hex(original)
	require.NoError(t, casStore.Put(context.Background(), hash, []byte("tampered")))

	refs := []domain.FileBlockRef{
		{VersionID: "v1", BlockIndex: 0, BlockHash: hash, Offset: 0, Length: len(original)},
	}
	err := checker.VerifyBlocks(context.Background(), refs)
	require.Error(t, err)
	require.ErrorIs(t, err, domain.ErrIntegrityFailed)
}

func TestVerifyMerkleRootMismatch(t *testing.T) {
	t.Parallel()

	checker := NewChecker(cas.New(filepath.Join(t.TempDir(), "cas")), merkle.NewService())
	err := checker.VerifyMerkleRoot([]string{"a", "b"}, "wrong-root")
	require.Error(t, err)
	require.ErrorIs(t, err, domain.ErrIntegrityFailed)
}
