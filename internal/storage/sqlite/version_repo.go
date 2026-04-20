package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"diploma/internal/domain"
)

type VersionRepository struct {
	db *sql.DB
}

func NewVersionRepository(db *DB) *VersionRepository {
	return &VersionRepository{db: db.Conn()}
}

func (r *VersionRepository) Create(ctx context.Context, version domain.FileVersion, blocks []domain.FileBlockRef) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const insertVersion = `
INSERT INTO file_versions (id, file_id, node_id, merkle_root, size_bytes, chunk_count, is_conflict, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
`
	if _, err := tx.ExecContext(ctx, insertVersion,
		version.ID, version.FileID, version.NodeID, version.MerkleRoot,
		version.SizeBytes, version.ChunkCount, boolToInt(version.IsConflict), version.CreatedAt,
	); err != nil {
		return fmt.Errorf("insert version: %w", err)
	}

	const insertParent = `INSERT INTO version_parents (version_id, parent_version_id) VALUES (?, ?)`
	for _, p := range version.Parents {
		if _, err := tx.ExecContext(ctx, insertParent, version.ID, p); err != nil {
			return fmt.Errorf("insert parent: %w", err)
		}
	}

	const insertBlock = `
INSERT INTO version_blocks (version_id, block_index, block_hash, offset_bytes, length_bytes)
VALUES (?, ?, ?, ?, ?)
`
	for _, b := range blocks {
		if _, err := tx.ExecContext(ctx, insertBlock,
			version.ID, b.BlockIndex, b.BlockHash, b.Offset, b.Length,
		); err != nil {
			return fmt.Errorf("insert version block: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (r *VersionRepository) GetLatestByFileID(ctx context.Context, fileID string) (domain.FileVersion, error) {
	const q = `
SELECT id, file_id, node_id, merkle_root, size_bytes, chunk_count, is_conflict, created_at
FROM file_versions
WHERE file_id = ?
ORDER BY created_at DESC
LIMIT 1
`
	v, err := r.scanVersion(ctx, q, fileID)
	if err != nil {
		return domain.FileVersion{}, err
	}
	parents, err := r.parentsByVersionID(ctx, v.ID)
	if err != nil {
		return domain.FileVersion{}, err
	}
	v.Parents = parents
	return v, nil
}

func (r *VersionRepository) ListByFileID(ctx context.Context, fileID string) ([]domain.FileVersion, error) {
	const q = `
SELECT id, file_id, node_id, merkle_root, size_bytes, chunk_count, is_conflict, created_at
FROM file_versions
WHERE file_id = ?
ORDER BY created_at DESC
`
	rows, err := r.db.QueryContext(ctx, q, fileID)
	if err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.FileVersion, 0)
	for rows.Next() {
		v, err := scanVersionRow(rows)
		if err != nil {
			return nil, err
		}
		parents, err := r.parentsByVersionID(ctx, v.ID)
		if err != nil {
			return nil, err
		}
		v.Parents = parents
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *VersionRepository) ListBlockRefsByVersionID(ctx context.Context, versionID string) ([]domain.FileBlockRef, error) {
	const q = `
SELECT version_id, block_index, block_hash, offset_bytes, length_bytes
FROM version_blocks
WHERE version_id = ?
ORDER BY block_index ASC
`
	rows, err := r.db.QueryContext(ctx, q, versionID)
	if err != nil {
		return nil, fmt.Errorf("list version blocks: %w", err)
	}
	defer rows.Close()

	out := make([]domain.FileBlockRef, 0)
	for rows.Next() {
		var ref domain.FileBlockRef
		if err := rows.Scan(&ref.VersionID, &ref.BlockIndex, &ref.BlockHash, &ref.Offset, &ref.Length); err != nil {
			return nil, fmt.Errorf("scan version block: %w", err)
		}
		out = append(out, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, domain.ErrNotFound
	}
	return out, nil
}

func (r *VersionRepository) parentsByVersionID(ctx context.Context, versionID string) ([]string, error) {
	const q = `SELECT parent_version_id FROM version_parents WHERE version_id = ? ORDER BY parent_version_id`
	rows, err := r.db.QueryContext(ctx, q, versionID)
	if err != nil {
		return nil, fmt.Errorf("list version parents: %w", err)
	}
	defer rows.Close()

	parents := make([]string, 0)
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("scan parent: %w", err)
		}
		parents = append(parents, p)
	}
	return parents, rows.Err()
}

func (r *VersionRepository) scanVersion(ctx context.Context, q string, args ...any) (domain.FileVersion, error) {
	var (
		v          domain.FileVersion
		isConflict int
	)
	err := r.db.QueryRowContext(ctx, q, args...).Scan(
		&v.ID, &v.FileID, &v.NodeID, &v.MerkleRoot, &v.SizeBytes, &v.ChunkCount, &isConflict, &v.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FileVersion{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.FileVersion{}, fmt.Errorf("scan version: %w", err)
	}
	v.IsConflict = isConflict == 1
	return v, nil
}

func scanVersionRow(rows *sql.Rows) (domain.FileVersion, error) {
	var (
		v          domain.FileVersion
		isConflict int
	)
	if err := rows.Scan(&v.ID, &v.FileID, &v.NodeID, &v.MerkleRoot, &v.SizeBytes, &v.ChunkCount, &isConflict, &v.CreatedAt); err != nil {
		return domain.FileVersion{}, fmt.Errorf("scan version row: %w", err)
	}
	v.IsConflict = isConflict == 1
	return v, nil
}
