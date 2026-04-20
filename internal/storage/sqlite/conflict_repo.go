package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"diploma/internal/domain"
)

type ConflictRepository struct {
	db *sql.DB
}

func NewConflictRepository(db *DB) *ConflictRepository {
	return &ConflictRepository{db: db.Conn()}
}

func (r *ConflictRepository) Create(ctx context.Context, rec domain.ConflictRecord) error {
	const q = `
INSERT INTO conflicts (
  id, file_id, local_version_id, remote_version_id, detected_at, status, resolution_strategy, resolved_version_id, resolved_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
`
	_, err := r.db.ExecContext(ctx, q,
		rec.ID, rec.FileID, rec.LocalVersionID, rec.RemoteVersionID,
		rec.DetectedAt, string(rec.Status), rec.Resolution, rec.ResolvedVersionID, rec.ResolvedAt,
	)
	if err != nil {
		return fmt.Errorf("create conflict: %w", err)
	}
	return nil
}

func (r *ConflictRepository) ListOpen(ctx context.Context) ([]domain.ConflictRecord, error) {
	const q = `
SELECT id, file_id, local_version_id, remote_version_id, detected_at, status, resolution_strategy, resolved_version_id, resolved_at
FROM conflicts
WHERE status = ?
ORDER BY detected_at DESC
`
	rows, err := r.db.QueryContext(ctx, q, string(domain.ConflictStatusOpen))
	if err != nil {
		return nil, fmt.Errorf("list open conflicts: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ConflictRecord, 0)
	for rows.Next() {
		var rec domain.ConflictRecord
		var status string
		if err := rows.Scan(
			&rec.ID, &rec.FileID, &rec.LocalVersionID, &rec.RemoteVersionID,
			&rec.DetectedAt, &status, &rec.Resolution, &rec.ResolvedVersionID, &rec.ResolvedAt,
		); err != nil {
			return nil, fmt.Errorf("scan conflict: %w", err)
		}
		rec.Status = domain.ConflictStatus(status)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *ConflictRepository) Resolve(ctx context.Context, conflictID, strategy string, resolvedVersionID *string) error {
	const q = `
UPDATE conflicts
SET status = ?, resolution_strategy = ?, resolved_version_id = ?, resolved_at = CURRENT_TIMESTAMP
WHERE id = ?
`
	res, err := r.db.ExecContext(ctx, q, string(domain.ConflictStatusResolved), strategy, resolvedVersionID, conflictID)
	if err != nil {
		return fmt.Errorf("resolve conflict: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}
