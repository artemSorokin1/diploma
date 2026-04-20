package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDefaultConfigIsValid(t *testing.T) {
	t.Parallel()
	cfg := Default()
	require.NoError(t, cfg.Validate())
}

func TestValidateRequiredFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		modify func(*Config)
	}{
		{"empty node.id", func(c *Config) { c.Node.ID = "" }},
		{"empty listen_addr", func(c *Config) { c.Node.ListenAddr = "" }},
		{"empty watch_dir", func(c *Config) { c.Node.WatchDir = "" }},
		{"empty cas_dir", func(c *Config) { c.Node.CASDir = "" }},
		{"empty sqlite_path", func(c *Config) { c.Node.SQLitePath = "" }},
		{"zero min_bytes", func(c *Config) { c.CDC.MinBytes = 0 }},
		{"min > avg", func(c *Config) { c.CDC.MinBytes = 200; c.CDC.AvgBytes = 100; c.CDC.MaxBytes = 300 }},
		{"zero pull_interval", func(c *Config) { c.Sync.PullInterval = 0 }},
		{"zero request_timeout", func(c *Config) { c.Sync.RequestTimeout = 0 }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := Default()
			tt.modify(&cfg)
			require.Error(t, cfg.Validate())
		})
	}
}

func TestLoadFromArgsWithFlags(t *testing.T) {
	t.Parallel()
	cfg, err := LoadFromArgs([]string{
		"--node-id", "test-node",
		"--listen-addr", ":9090",
	})
	require.NoError(t, err)
	require.Equal(t, "test-node", cfg.Node.ID)
	require.Equal(t, ":9090", cfg.Node.ListenAddr)
	require.Equal(t, 10*time.Second, cfg.Sync.PullInterval)
}
