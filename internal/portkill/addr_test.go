package portkill

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPortFromListenAddr(t *testing.T) {
	t.Parallel()
	require.Equal(t, "8081", PortFromListenAddr(":8081"))
	require.Equal(t, "8081", PortFromListenAddr("127.0.0.1:8081"))
	require.Equal(t, "", PortFromListenAddr("bad"))
}

func TestPortFromListenAddr_Extended(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"colon_prefix", ":9090", "9090"},
		{"ipv4", "0.0.0.0:8080", "8080"},
		{"ipv6_bracket", "[::]:3000", "3000"},
		{"localhost", "localhost:4000", "4000"},
		{"empty", "", ""},
		{"spaces", "  :8081  ", "8081"},
		{"no_port", "hostname", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, PortFromListenAddr(tt.input))
		})
	}
}

func TestReleaseNonexistentPort(t *testing.T) {
	t.Parallel()
	err := Release(":59999")
	require.NoError(t, err)
}
