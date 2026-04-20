//go:build windows

package portkill

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Release tries to stop processes listening on the given port (best-effort).
func Release(addr string) error {
	port := PortFromListenAddr(addr)
	if port == "" {
		return fmt.Errorf("portkill: invalid listen address %q", addr)
	}
	// netstat -ano: last column is PID; filter LISTENING lines for our port.
	cmd := exec.Command("cmd", "/c", "netstat", "-ano")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	pids := parseNetstatListeningPIDs(string(out), port)
	for _, pid := range pids {
		if pid == os.Getpid() {
			continue
		}
		_ = exec.Command("taskkill", "/F", "/PID", strconv.Itoa(pid)).Run()
	}
	time.Sleep(150 * time.Millisecond)
	return nil
}

func parseNetstatListeningPIDs(output, port string) []int {
	var res []int
	portSuffix := ":" + port
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, "LISTENING") {
			continue
		}
		if !strings.Contains(line, portSuffix) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		pidStr := fields[len(fields)-1]
		pid, err := strconv.Atoi(pidStr)
		if err != nil || pid <= 0 {
			continue
		}
		res = append(res, pid)
	}
	return res
}
