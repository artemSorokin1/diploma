//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package portkill

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Release terminates any process that is currently listening on the TCP port
// implied by addr (e.g. ":8081" → port 8081). Used so a new node can bind after
// a crashed instance that left no pid file, or a stray listener.
func Release(addr string) error {
	port := PortFromListenAddr(addr)
	if port == "" {
		return fmt.Errorf("portkill: invalid listen address %q", addr)
	}
	pids := listListenPIDs(port)
	for _, pid := range pids {
		if pid == os.Getpid() {
			continue
		}
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
	time.Sleep(150 * time.Millisecond)
	pids = listListenPIDs(port)
	for _, pid := range pids {
		if pid == os.Getpid() {
			continue
		}
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	time.Sleep(100 * time.Millisecond)
	return nil
}

func listListenPIDs(port string) []int {
	cmd := exec.Command("lsof", "-nP", "-iTCP:"+port, "-sTCP:LISTEN", "-t")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var res []int
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		pid, err := strconv.Atoi(line)
		if err != nil || pid <= 0 {
			continue
		}
		res = append(res, pid)
	}
	return res
}
