package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"diploma/internal/domain"
)

type PeerRepository struct {
	db *sql.DB
}

func NewPeerRepository(db *DB) *PeerRepository {
	return &PeerRepository{db: db.Conn()}
}

func (r *PeerRepository) ListActive(ctx context.Context) ([]domain.Peer, error) {
	const q = `
SELECT id, base_url, is_active, last_seen_at
FROM peers
WHERE is_active = 1
ORDER BY id
`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list active peers: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Peer, 0)
	for rows.Next() {
		var p domain.Peer
		var active int
		if err := rows.Scan(&p.ID, &p.BaseURL, &active, &p.LastSeenAt); err != nil {
			return nil, fmt.Errorf("scan peer: %w", err)
		}
		p.Active = active == 1
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *PeerRepository) Upsert(ctx context.Context, peer domain.Peer) error {
	const q = `
INSERT INTO peers (id, base_url, is_active, last_seen_at, created_at)
VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(id) DO UPDATE SET
  base_url = excluded.base_url,
  is_active = excluded.is_active,
  last_seen_at = excluded.last_seen_at
`
	_, err := r.db.ExecContext(ctx, q, peer.ID, peer.BaseURL, boolToInt(peer.Active), peer.LastSeenAt)
	if err != nil {
		return fmt.Errorf("upsert peer: %w", err)
	}
	return nil
}
