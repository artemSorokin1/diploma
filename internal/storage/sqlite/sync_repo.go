package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"diploma/internal/domain"
)

type SyncSessionRepository struct {
	db *sql.DB
}

func NewSyncSessionRepository(db *DB) *SyncSessionRepository {
	return &SyncSessionRepository{db: db.Conn()}
}

func (r *SyncSessionRepository) Create(ctx context.Context, sess domain.SyncSession) error {
	const q = `
INSERT INTO sync_sessions (id, peer_id, direction, started_at, finished_at, status, bytes_sent, bytes_received, blocks_sent, blocks_received, error_text)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`
	_, err := r.db.ExecContext(ctx, q,
		sess.ID, sess.PeerID, string(sess.Direction), sess.StartedAt, sess.FinishedAt,
		string(sess.Status), sess.BytesSent, sess.BytesReceived, sess.BlocksSent, sess.BlocksReceived, sess.ErrorText,
	)
	if err != nil {
		return fmt.Errorf("create sync session: %w", err)
	}
	return nil
}

func (r *SyncSessionRepository) Finish(ctx context.Context, sess domain.SyncSession) error {
	const q = `
UPDATE sync_sessions
SET finished_at = ?, status = ?, bytes_sent = ?, bytes_received = ?, blocks_sent = ?, blocks_received = ?, error_text = ?
WHERE id = ?
`
	_, err := r.db.ExecContext(ctx, q,
		sess.FinishedAt, string(sess.Status), sess.BytesSent, sess.BytesReceived, sess.BlocksSent, sess.BlocksReceived, sess.ErrorText,
		sess.ID,
	)
	if err != nil {
		return fmt.Errorf("finish sync session: %w", err)
	}
	return nil
}
