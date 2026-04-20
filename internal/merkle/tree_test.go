package merkle

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRootDeterministicEvenLeaves(t *testing.T) {
	t.Parallel()

	svc := NewService()
	leaves := []string{"a1", "b2", "c3", "d4"}

	r1, err := svc.Root(leaves)
	require.NoError(t, err)
	r2, err := svc.Root(leaves)
	require.NoError(t, err)
	require.Equal(t, r1, r2)
}

func TestRootDeterministicOddLeaves(t *testing.T) {
	t.Parallel()

	svc := NewService()
	leaves := []string{"a1", "b2", "c3"}

	r1, err := svc.Root(leaves)
	require.NoError(t, err)
	r2, err := svc.Root(leaves)
	require.NoError(t, err)
	require.Equal(t, r1, r2)
}

func TestRootEmptyInputError(t *testing.T) {
	t.Parallel()

	svc := NewService()
	_, err := svc.Root(nil)
	require.Error(t, err)
}
