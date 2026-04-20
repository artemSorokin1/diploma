//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package pidfile

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// ReplacePrevious terminates the process that previously wrote pidPath (if any),
// so a new instance can bind the same listen address without "address already in use".
func ReplacePrevious(pidPath string) error {
	pid, err := readPID(pidPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if pid <= 0 || pid == os.Getpid() {
		Remove(pidPath)
		return nil
	}
	// Does that PID exist?
	if err := syscall.Kill(pid, 0); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			Remove(pidPath)
			return nil
		}
		if err == syscall.EINVAL {
			Remove(pidPath)
			return nil
		}
	}
	_ = syscall.Kill(pid, syscall.SIGTERM)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := syscall.Kill(pid, 0); err == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		time.Sleep(100 * time.Millisecond)
	}
	Remove(pidPath)
	return nil
}
