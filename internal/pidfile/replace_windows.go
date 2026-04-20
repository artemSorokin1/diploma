//go:build windows

package pidfile

import (
	"fmt"
	"os"
	"os/exec"
	"time"
)

// ReplacePrevious terminates the previous sdsync instance registered in pidPath.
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
	cmd := exec.Command("taskkill", "/F", "/PID", fmt.Sprint(pid))
	_ = cmd.Run()
	time.Sleep(200 * time.Millisecond)
	Remove(pidPath)
	return nil
}
