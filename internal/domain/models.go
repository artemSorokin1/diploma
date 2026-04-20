package domain

import "time"

type Node struct {
	ID         string
	ListenAddr string
}

type Peer struct {
	ID         string
	BaseURL    string
	LastSeenAt *time.Time
	Active     bool
}

type FileEntry struct {
	ID        string
	Path      string
	Deleted   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type FileVersion struct {
	ID         string
	FileID     string
	NodeID     string
	Parents    []string
	MerkleRoot string
	SizeBytes  int64
	ChunkCount int
	IsConflict bool
	CreatedAt  time.Time
}

type Block struct {
	Hash      string
	SizeBytes int
	CASPath   string
	CreatedAt time.Time
}

type FileBlockRef struct {
	VersionID  string
	BlockIndex int
	BlockHash  string
	Offset     int64
	Length     int
}

type SyncSession struct {
	ID             string
	PeerID         string
	Direction      SyncDirection
	Status         SyncStatus
	StartedAt      time.Time
	FinishedAt     *time.Time
	BytesSent      int64
	BytesReceived  int64
	BlocksSent     int
	BlocksReceived int
	ErrorText      string
}

type ConflictRecord struct {
	ID                string
	FileID            string
	LocalVersionID    string
	RemoteVersionID   string
	DetectedAt        time.Time
	Status            ConflictStatus
	Resolution        string
	ResolvedVersionID *string
	ResolvedAt        *time.Time
}

type SyncDirection string

const (
	SyncDirectionPush SyncDirection = "push"
	SyncDirectionPull SyncDirection = "pull"
)

type SyncStatus string

const (
	SyncStatusRunning SyncStatus = "running"
	SyncStatusSuccess SyncStatus = "success"
	SyncStatusFailed  SyncStatus = "failed"
)

type ConflictStatus string

const (
	ConflictStatusOpen     ConflictStatus = "open"
	ConflictStatusResolved ConflictStatus = "resolved"
)
