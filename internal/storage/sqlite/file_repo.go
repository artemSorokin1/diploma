package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"diploma/internal/domain"
)

type FileRepository struct {
	db *sql.DB
}

func NewFileRepository(db *DB) *FileRepository {
	return &FileRepository{db: db.Conn()}
}

func (r *FileRepository) Upsert(ctx context.Context, file domain.FileEntry) error {
	const q = `
INSERT INTO files (id, path, is_deleted, created_at, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(path) DO UPDATE SET
  id = excluded.id,
  is_deleted = excluded.is_deleted,
  updated_at = excluded.updated_at
`
	_, err := r.db.ExecContext(ctx, q, file.ID, file.Path, boolToInt(file.Deleted), file.CreatedAt, file.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert file: %w", err)
	}
	return nil
}

func (r *FileRepository) GetByPath(ctx context.Context, path string) (domain.FileEntry, error) {
	const q = `SELECT id, path, is_deleted, created_at, updated_at FROM files WHERE path = ?`
	var file domain.FileEntry
	var deleted int
	err := r.db.QueryRowContext(ctx, q, path).Scan(
		&file.ID, &file.Path, &deleted, &file.CreatedAt, &file.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FileEntry{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.FileEntry{}, fmt.Errorf("get file by path: %w", err)
	}
	file.Deleted = deleted == 1
	return file, nil
}

func (r *FileRepository) List(ctx context.Context) ([]domain.FileEntry, error) {
	const q = `SELECT id, path, is_deleted, created_at, updated_at FROM files ORDER BY path`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	defer rows.Close()

	out := make([]domain.FileEntry, 0)
	for rows.Next() {
		var file domain.FileEntry
		var deleted int
		if err := rows.Scan(&file.ID, &file.Path, &deleted, &file.CreatedAt, &file.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan file: %w", err)
		}
		file.Deleted = deleted == 1
		out = append(out, file)
	}
	return out, rows.Err()
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
