package pidfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Path returns the PID file path for a node data directory (directory that contains sdsync.db).
func Path(dataDir string) string {
	return filepath.Join(dataDir, "sdsync.pid")
}

// Write writes the current process ID to the PID file.
func Write(pidPath string) error {
	return os.WriteFile(pidPath, []byte(fmt.Sprintf("%d\n", os.Getpid())), 0o600)
}

// Remove deletes the PID file (best-effort).
func Remove(pidPath string) {
	_ = os.Remove(pidPath)
}

func readPID(pidPath string) (int, error) {
	data, err := os.ReadFile(pidPath)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}
