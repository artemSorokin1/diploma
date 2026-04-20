package httpapi

type HealthResponse struct {
	NodeID string `json:"node_id"`
	Status string `json:"status"`
	Time   string `json:"time"`
}

type PeerDTO struct {
	ID         string  `json:"id"`
	BaseURL    string  `json:"base_url"`
	LastSeenAt *string `json:"last_seen_at,omitempty"`
}

type PeersResponse struct {
	Peers []PeerDTO `json:"peers"`
}

type FileDTO struct {
	ID              string `json:"id"`
	Path            string `json:"path"`
	LatestVersionID string `json:"latest_version_id,omitempty"`
}

type FilesResponse struct {
	Files []FileDTO `json:"files"`
}

type VersionDTO struct {
	ID         string   `json:"id"`
	FileID     string   `json:"file_id"`
	NodeID     string   `json:"node_id"`
	Parents    []string `json:"parents"`
	MerkleRoot string   `json:"merkle_root"`
	CreatedAt  string   `json:"created_at"`
}

type VersionsResponse struct {
	FileID   string       `json:"file_id"`
	Versions []VersionDTO `json:"versions"`
}

type LatestVersionResponse struct {
	FileID  string     `json:"file_id"`
	Version VersionDTO `json:"version"`
}

type SyncAnnounceRequest struct {
	FromNodeID       string   `json:"from_node_id"`
	FileID           string   `json:"file_id"`
	Path             string   `json:"path"`
	VersionID        string   `json:"version_id"`
	ParentVersionIDs []string `json:"parent_version_ids"`
	MerkleRoot       string   `json:"merkle_root"`
	SizeBytes        int64    `json:"size_bytes"`
	ChunkCount       int      `json:"chunk_count"`
	CreatedAt        string   `json:"created_at"`
}

type SyncAnnounceResponse struct {
	Accepted bool   `json:"accepted"`
	NeedDiff bool   `json:"need_diff"`
	Reason   string `json:"reason,omitempty"`
}

type SyncDiffRequest struct {
	FileID      string   `json:"file_id"`
	VersionID   string   `json:"version_id"`
	BlockHashes []string `json:"block_hashes"`
}

type SyncDiffResponse struct {
	MissingHashes    []string `json:"missing_hashes"`
	AlreadyHaveCount int      `json:"already_have_count"`
}

type VersionBlockRefDTO struct {
	Index       int    `json:"index"`
	Hash        string `json:"hash"`
	OffsetBytes int64  `json:"offset_bytes"`
	LengthBytes int    `json:"length_bytes"`
}

type BlocksHasRequest struct {
	Hashes []string `json:"hashes"`
}

type BlocksHasResponse struct {
	Present []string `json:"present"`
	Missing []string `json:"missing"`
}

type BlockPayloadDTO struct {
	Hash      string `json:"hash"`
	DataB64   string `json:"data_b64"`
	SizeBytes int    `json:"size_bytes"`
}

type BlocksBatchRequest struct {
	Blocks []BlockPayloadDTO `json:"blocks"`
}

type BlocksBatchResponse struct {
	Stored   []string `json:"stored"`
	Rejected []string `json:"rejected"`
}

type SyncFinalizeRequest struct {
	FileID           string               `json:"file_id"`
	Path             string               `json:"path"`
	VersionID        string               `json:"version_id"`
	ParentVersionIDs []string             `json:"parent_version_ids"`
	MerkleRoot       string               `json:"merkle_root"`
	Blocks           []VersionBlockRefDTO `json:"blocks"`
	SourceNodeID     string               `json:"source_node_id"`
	CreatedAt        string               `json:"created_at"`
}

type SyncFinalizeResponse struct {
	Applied          bool   `json:"applied"`
	ConflictDetected bool   `json:"conflict_detected"`
	Reason           string `json:"reason,omitempty"`
}

type MetricsResponse struct {
	SyncSessionsTotal       int64 `json:"sync_sessions_total"`
	BytesSentTotal          int64 `json:"bytes_sent_total"`
	BytesReceivedTotal      int64 `json:"bytes_received_total"`
	ConflictsTotal          int64 `json:"conflicts_total"`
	IntegrityFailuresTotal  int64 `json:"integrity_failures_total"`
	RetriesTotal            int64 `json:"retries_total"`
	LastSyncDurationMS      int64 `json:"last_sync_duration_ms"`
	BlocksSentTotal         int64 `json:"blocks_sent_total"`
	BlocksReceivedTotal     int64 `json:"blocks_received_total"`
	BlocksDeduplicatedTotal int64 `json:"blocks_deduplicated_total"`
}

type ConflictDTO struct {
	ID              string `json:"id"`
	FileID          string `json:"file_id"`
	LocalVersionID  string `json:"local_version_id"`
	RemoteVersionID string `json:"remote_version_id"`
	DetectedAt      string `json:"detected_at"`
	Status          string `json:"status"`
}

type ConflictsListResponse struct {
	Conflicts []ConflictDTO `json:"conflicts"`
}

type ConflictResolveRequest struct {
	ConflictID string `json:"conflict_id"`
	Strategy   string `json:"strategy"`
}

type ConflictResolveResponse struct {
	Status            string `json:"status"`
	ResolvedVersionID string `json:"resolved_version_id"`
}
