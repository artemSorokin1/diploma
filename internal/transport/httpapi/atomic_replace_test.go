package httpapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAtomicWriteNewFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dst := filepath.Join(dir, "subdir", "out.txt")

	err := atomicWriteNewFile(dst, func(f *os.File) error {
		_, err := f.WriteString("hello atomic")
		return err
	})
	require.NoError(t, err)

	data, err := os.ReadFile(dst)
	require.NoError(t, err)
	require.Equal(t, "hello atomic", string(data))
}

func TestAtomicWriteNewFileReplacesExisting(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dst := filepath.Join(dir, "x.bin")
	require.NoError(t, os.WriteFile(dst, []byte("old"), 0o644))

	err := atomicWriteNewFile(dst, func(f *os.File) error {
		_, err := f.WriteString("new")
		return err
	})
	require.NoError(t, err)

	data, err := os.ReadFile(dst)
	require.NoError(t, err)
	require.Equal(t, "new", string(data))
}
