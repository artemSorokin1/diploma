package config

import "time"

type Config struct {
	Node NodeConfig `mapstructure:"node"`
	Log  LogConfig  `mapstructure:"log"`
	CDC  CDCConfig  `mapstructure:"cdc"`
	Sync SyncConfig `mapstructure:"sync"`
}

type NodeConfig struct {
	ID         string   `mapstructure:"id"`
	ListenAddr string   `mapstructure:"listen_addr"`
	WatchDir   string   `mapstructure:"watch_dir"`
	CASDir     string   `mapstructure:"cas_dir"`
	SQLitePath string   `mapstructure:"sqlite_path"`
	Peers      []string `mapstructure:"peers"`
}

type LogConfig struct {
	Level  string `mapstructure:"level"`
	Format string `mapstructure:"format"`
}

type CDCConfig struct {
	MinBytes int `mapstructure:"min_bytes"`
	AvgBytes int `mapstructure:"avg_bytes"`
	MaxBytes int `mapstructure:"max_bytes"`
}

type SyncConfig struct {
	PullInterval   time.Duration `mapstructure:"pull_interval"`
	RequestTimeout time.Duration `mapstructure:"request_timeout"`
}

func Default() Config {
	return Config{
		Node: NodeConfig{
			ID:         "node-1",
			ListenAddr: ":8081",
			WatchDir:   "./data/watch",
			CASDir:     "./data/cas",
			SQLitePath: "./data/sdsync.db",
			Peers:      []string{},
		},
		Log: LogConfig{
			Level:  "info",
			Format: "text",
		},
		CDC: CDCConfig{
			MinBytes: 4 * 1024,
			AvgBytes: 8 * 1024,
			MaxBytes: 16 * 1024,
		},
		Sync: SyncConfig{
			PullInterval:   10 * time.Second,
			RequestTimeout: 5 * time.Second,
		},
	}
}
