package portkill

import (
	"net"
	"strings"
)

// PortFromListenAddr extracts the TCP port from Listen-style addresses such as
// ":8081", "0.0.0.0:8081", "[::]:8081", "127.0.0.1:8081".
func PortFromListenAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	if strings.HasPrefix(addr, ":") {
		return strings.TrimPrefix(addr, ":")
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	return port
}
