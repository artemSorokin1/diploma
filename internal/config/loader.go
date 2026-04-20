package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

func Load() (Config, error) {
	return LoadFromArgs(os.Args[1:])
}

func LoadFromArgs(args []string) (Config, error) {
	cfg := Default()

	flags := pflag.NewFlagSet("sdsync", pflag.ContinueOnError)
	flags.String("config", "", "path to config file")
	flags.String("node-id", "", "node id")
	flags.String("listen-addr", "", "listen address")
	flags.String("watch-dir", "", "watch directory")
	flags.String("cas-dir", "", "CAS directory")
	flags.String("sqlite-path", "", "path to sqlite db")
	if err := flags.Parse(args); err != nil {
		return Config{}, fmt.Errorf("parse flags: %w", err)
	}

	v := viper.New()
	v.SetConfigType("yaml")
	v.SetEnvPrefix("SDSYNC")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	applyDefaults(v, cfg)

	configPath, _ := flags.GetString("config")
	if configPath != "" {
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	}

	overrideFromFlags(v, flags)

	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("unmarshal config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func applyDefaults(v *viper.Viper, cfg Config) {
	v.SetDefault("node.id", cfg.Node.ID)
	v.SetDefault("node.listen_addr", cfg.Node.ListenAddr)
	v.SetDefault("node.watch_dir", cfg.Node.WatchDir)
	v.SetDefault("node.cas_dir", cfg.Node.CASDir)
	v.SetDefault("node.sqlite_path", cfg.Node.SQLitePath)
	v.SetDefault("node.peers", cfg.Node.Peers)
	v.SetDefault("log.level", cfg.Log.Level)
	v.SetDefault("log.format", cfg.Log.Format)
	v.SetDefault("cdc.min_bytes", cfg.CDC.MinBytes)
	v.SetDefault("cdc.avg_bytes", cfg.CDC.AvgBytes)
	v.SetDefault("cdc.max_bytes", cfg.CDC.MaxBytes)
	v.SetDefault("sync.pull_interval", cfg.Sync.PullInterval.String())
	v.SetDefault("sync.request_timeout", cfg.Sync.RequestTimeout.String())
}

func overrideFromFlags(v *viper.Viper, flags *pflag.FlagSet) {
	flagToKey := map[string]string{
		"node-id":     "node.id",
		"listen-addr": "node.listen_addr",
		"watch-dir":   "node.watch_dir",
		"cas-dir":     "node.cas_dir",
		"sqlite-path": "node.sqlite_path",
	}

	for flagName, key := range flagToKey {
		val, _ := flags.GetString(flagName)
		if val != "" {
			v.Set(key, val)
		}
	}
}

func (c Config) Validate() error {
	if c.Node.ID == "" {
		return errors.New("node.id is required")
	}
	if c.Node.ListenAddr == "" {
		return errors.New("node.listen_addr is required")
	}
	if c.Node.WatchDir == "" {
		return errors.New("node.watch_dir is required")
	}
	if c.Node.CASDir == "" {
		return errors.New("node.cas_dir is required")
	}
	if c.Node.SQLitePath == "" {
		return errors.New("node.sqlite_path is required")
	}
	if c.CDC.MinBytes <= 0 || c.CDC.AvgBytes <= 0 || c.CDC.MaxBytes <= 0 {
		return errors.New("cdc chunk sizes must be > 0")
	}
	if !(c.CDC.MinBytes <= c.CDC.AvgBytes && c.CDC.AvgBytes <= c.CDC.MaxBytes) {
		return errors.New("cdc sizes must satisfy min <= avg <= max")
	}
	if c.Sync.PullInterval <= 0 {
		return errors.New("sync.pull_interval must be > 0")
	}
	if c.Sync.RequestTimeout <= 0 {
		return errors.New("sync.request_timeout must be > 0")
	}
	return nil
}
