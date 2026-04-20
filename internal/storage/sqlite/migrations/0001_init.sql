PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS peers (
  id TEXT PRIMARY KEY,
  base_url TEXT NOT NULL UNIQUE,
  is_active INTEGER NOT NULL DEFAULT 1,
  last_seen_at DATETIME,
  created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS files (
  id TEXT PRIMARY KEY,
  path TEXT NOT NULL UNIQUE,
  is_deleted INTEGER NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS blocks (
  hash TEXT PRIMARY KEY,
  size_bytes INTEGER NOT NULL,
  cas_path TEXT NOT NULL,
  created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS file_versions (
  id TEXT PRIMARY KEY,
  file_id TEXT NOT NULL,
  node_id TEXT NOT NULL,
  merkle_root TEXT NOT NULL,
  size_bytes INTEGER NOT NULL,
  chunk_count INTEGER NOT NULL,
  is_conflict INTEGER NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL,
  FOREIGN KEY(file_id) REFERENCES files(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_parents (
  version_id TEXT NOT NULL,
  parent_version_id TEXT NOT NULL,
  PRIMARY KEY(version_id, parent_version_id),
  FOREIGN KEY(version_id) REFERENCES file_versions(id) ON DELETE CASCADE,
  FOREIGN KEY(parent_version_id) REFERENCES file_versions(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS version_blocks (
  version_id TEXT NOT NULL,
  block_index INTEGER NOT NULL,
  block_hash TEXT NOT NULL,
  offset_bytes INTEGER NOT NULL,
  length_bytes INTEGER NOT NULL,
  PRIMARY KEY(version_id, block_index),
  FOREIGN KEY(version_id) REFERENCES file_versions(id) ON DELETE CASCADE,
  FOREIGN KEY(block_hash) REFERENCES blocks(hash)
);

CREATE TABLE IF NOT EXISTS sync_sessions (
  id TEXT PRIMARY KEY,
  peer_id TEXT NOT NULL,
  direction TEXT NOT NULL,
  started_at DATETIME NOT NULL,
  finished_at DATETIME,
  status TEXT NOT NULL,
  bytes_sent INTEGER NOT NULL DEFAULT 0,
  bytes_received INTEGER NOT NULL DEFAULT 0,
  blocks_sent INTEGER NOT NULL DEFAULT 0,
  blocks_received INTEGER NOT NULL DEFAULT 0,
  error_text TEXT,
  FOREIGN KEY(peer_id) REFERENCES peers(id)
);

CREATE TABLE IF NOT EXISTS conflicts (
  id TEXT PRIMARY KEY,
  file_id TEXT NOT NULL,
  local_version_id TEXT NOT NULL,
  remote_version_id TEXT NOT NULL,
  detected_at DATETIME NOT NULL,
  status TEXT NOT NULL,
  resolution_strategy TEXT,
  resolved_version_id TEXT,
  resolved_at DATETIME,
  FOREIGN KEY(file_id) REFERENCES files(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_files_path ON files(path);
CREATE INDEX IF NOT EXISTS idx_versions_file_created ON file_versions(file_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_version_blocks_version ON version_blocks(version_id);
CREATE INDEX IF NOT EXISTS idx_version_blocks_hash ON version_blocks(block_hash);
CREATE INDEX IF NOT EXISTS idx_sessions_peer_started ON sync_sessions(peer_id, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_conflicts_file_status ON conflicts(file_id, status);
