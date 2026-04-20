package domain

import "context"

type FileRepository interface {
	Upsert(ctx context.Context, file FileEntry) error
	GetByPath(ctx context.Context, path string) (FileEntry, error)
	List(ctx context.Context) ([]FileEntry, error)
}

type VersionRepository interface {
	Create(ctx context.Context, version FileVersion, blocks []FileBlockRef) error
	GetLatestByFileID(ctx context.Context, fileID string) (FileVersion, error)
	ListByFileID(ctx context.Context, fileID string) ([]FileVersion, error)
	ListBlockRefsByVersionID(ctx context.Context, versionID string) ([]FileBlockRef, error)
}

type BlockRepository interface {
	SaveBlockMetadata(ctx context.Context, block Block) error
	HasBlock(ctx context.Context, hash string) (bool, error)
	GetBlock(ctx context.Context, hash string) (Block, error)
}

type PeerRepository interface {
	ListActive(ctx context.Context) ([]Peer, error)
	Upsert(ctx context.Context, peer Peer) error
}

type ConflictRepository interface {
	Create(ctx context.Context, rec ConflictRecord) error
	ListOpen(ctx context.Context) ([]ConflictRecord, error)
	Resolve(ctx context.Context, conflictID, strategy string, resolvedVersionID *string) error
}

type CASStore interface {
	Put(ctx context.Context, hash string, data []byte) error
	Get(ctx context.Context, hash string) ([]byte, error)
	Has(ctx context.Context, hash string) (bool, error)
	RelativePath(hash string) string
}

type Chunk struct {
	Index  int
	Offset int64
	Data   []byte
}

type Chunker interface {
	Chunk(ctx context.Context, payload []byte) ([]Chunk, error)
}

type MerkleService interface {
	Root(blockHashes []string) (string, error)
}

type IDGenerator interface {
	NewID() string
}

type IntegrityChecker interface {
	VerifyBlocks(ctx context.Context, refs []FileBlockRef) error
	VerifyMerkleRoot(blockHashes []string, expectedRoot string) error
}

type ConflictResolver interface {
	Resolve(ctx context.Context, localVersion, remoteVersion FileVersion) (ConflictRecord, error)
}

type SyncSessionRepository interface {
	Create(ctx context.Context, sess SyncSession) error
	Finish(ctx context.Context, sess SyncSession) error
}

type MetricsCollector interface {
	IncSyncSessionsTotal()
	AddBytesSent(n int64)
	AddBytesReceived(n int64)
	IncConflictsTotal()
	IncIntegrityFailuresTotal()
	ObserveSyncDurationMS(ms int64)
}
