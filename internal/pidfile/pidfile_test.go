package pidfile

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPath(t *testing.T) {
	got := Path("/tmp/data")
	require.Equal(t, filepath.Join("/tmp/data", "sdsync.pid"), got)
}

func TestWriteAndRemove(t *testing.T) {
	dir := t.TempDir()
	pidPath := Path(dir)

	require.NoError(t, Write(pidPath))

	data, err := os.ReadFile(pidPath)
	require.NoError(t, err)

	pid, err := strconv.Atoi(string(data[:len(data)-1]))
	require.NoError(t, err)
	require.Equal(t, os.Getpid(), pid)

	Remove(pidPath)
	_, err = os.Stat(pidPath)
	require.True(t, os.IsNotExist(err))
}

func TestRemoveNonExistent(t *testing.T) {
	Remove(filepath.Join(t.TempDir(), "nonexistent.pid"))
}

func TestReadPID(t *testing.T) {
	dir := t.TempDir()
	pidPath := filepath.Join(dir, "test.pid")

	require.NoError(t, os.WriteFile(pidPath, []byte("12345\n"), 0o600))
	pid, err := readPID(pidPath)
	require.NoError(t, err)
	require.Equal(t, 12345, pid)
}

func TestReadPID_Invalid(t *testing.T) {
	dir := t.TempDir()
	pidPath := filepath.Join(dir, "test.pid")

	require.NoError(t, os.WriteFile(pidPath, []byte("not-a-number\n"), 0o600))
	_, err := readPID(pidPath)
	require.Error(t, err)
}

func TestReadPID_Missing(t *testing.T) {
	_, err := readPID(filepath.Join(t.TempDir(), "missing.pid"))
	require.Error(t, err)
}
