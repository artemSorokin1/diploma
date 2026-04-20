package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"diploma/internal/domain"
)

type BlockRepository struct {
	db *sql.DB
}

func NewBlockRepository(db *DB) *BlockRepository {
	return &BlockRepository{db: db.Conn()}
}

func (r *BlockRepository) SaveBlockMetadata(ctx context.Context, block domain.Block) error {
	const q = `
INSERT INTO blocks (hash, size_bytes, cas_path, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(hash) DO NOTHING
`
	if _, err := r.db.ExecContext(ctx, q, block.Hash, block.SizeBytes, block.CASPath, block.CreatedAt); err != nil {
		return fmt.Errorf("save block metadata: %w", err)
	}
	return nil
}

func (r *BlockRepository) HasBlock(ctx context.Context, hash string) (bool, error) {
	const q = `SELECT 1 FROM blocks WHERE hash = ?`
	var marker int
	err := r.db.QueryRowContext(ctx, q, hash).Scan(&marker)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("has block: %w", err)
	}
	return true, nil
}

func (r *BlockRepository) GetBlock(ctx context.Context, hash string) (domain.Block, error) {
	const q = `SELECT hash, size_bytes, cas_path, created_at FROM blocks WHERE hash = ?`
	var b domain.Block
	err := r.db.QueryRowContext(ctx, q, hash).Scan(&b.Hash, &b.SizeBytes, &b.CASPath, &b.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Block{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Block{}, fmt.Errorf("get block: %w", err)
	}
	return b, nil
}
