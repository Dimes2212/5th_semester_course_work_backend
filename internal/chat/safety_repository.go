package chat

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func findConversationPeer(ctx context.Context, db rowQuerier, conversationID, userID string) (string, error) {
	var peerID string
	err := db.QueryRow(ctx, `
		SELECT CASE WHEN c.initiator_id = $2 THEN l.author_id ELSE c.initiator_id END
		FROM conversations AS c JOIN listings AS l ON l.id = c.listing_id
		WHERE c.id = $1 AND $2 IN (c.initiator_id, l.author_id)
	`, conversationID, userID).Scan(&peerID)
	return peerID, err
}

// Block changes, conversation creation and message writes use the same lock in both directions.
// The block check runs in a separate statement after acquiring the lock for a fresh snapshot.
func lockUserPair(ctx context.Context, tx pgx.Tx, userID, peerID string) error {
	_, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended(
			LEAST($1::uuid, $2::uuid)::text || GREATEST($1::uuid, $2::uuid)::text, 0
		))
	`, userID, peerID)
	return err
}

func lockConversation(ctx context.Context, tx pgx.Tx, conversationID string) error {
	var id string
	return tx.QueryRow(ctx, "SELECT id FROM conversations WHERE id = $1 FOR KEY SHARE", conversationID).Scan(&id)
}

func readSafety(ctx context.Context, db rowQuerier, userID, peerID string) (Safety, error) {
	var safety Safety
	var blockedByPeer bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2
		), EXISTS (
			SELECT 1 FROM user_blocks WHERE blocker_id = $2 AND blocked_user_id = $1
		)
	`, userID, peerID).Scan(&safety.BlockedByMe, &blockedByPeer)
	safety.CanSend = !safety.BlockedByMe && !blockedByPeer
	return safety, err
}

func (r *Repository) GetSafety(ctx context.Context, conversationID, userID string) (Safety, error) {
	peerID, err := findConversationPeer(ctx, r.db, conversationID, userID)
	if err != nil {
		return Safety{}, err
	}
	return readSafety(ctx, r.db, userID, peerID)
}

func (r *Repository) SetBlock(ctx context.Context, conversationID, userID string, blocked bool) (Safety, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Safety{}, err
	}
	defer tx.Rollback(ctx)

	peerID, err := findConversationPeer(ctx, tx, conversationID, userID)
	if err != nil {
		return Safety{}, err
	}
	if err := lockUserPair(ctx, tx, userID, peerID); err != nil {
		return Safety{}, err
	}
	if err := lockConversation(ctx, tx, conversationID); err != nil {
		return Safety{}, err
	}

	if blocked {
		_, err = tx.Exec(ctx, `
			INSERT INTO user_blocks (blocker_id, blocked_user_id)
			VALUES ($1, $2) ON CONFLICT DO NOTHING
		`, userID, peerID)
	} else {
		_, err = tx.Exec(ctx, "DELETE FROM user_blocks WHERE blocker_id = $1 AND blocked_user_id = $2", userID, peerID)
	}
	if err != nil {
		return Safety{}, err
	}

	safety, err := readSafety(ctx, tx, userID, peerID)
	if err != nil {
		return Safety{}, err
	}
	return safety, tx.Commit(ctx)
}

func (r *Repository) CreateReport(ctx context.Context, conversationID, reporterID string, messageID *string, reason string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	peerID, err := findConversationPeer(ctx, tx, conversationID, reporterID)
	if err != nil {
		return err
	}
	if err := lockConversation(ctx, tx, conversationID); err != nil {
		return err
	}
	if messageID != nil {
		var valid bool
		err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM messages WHERE id = $1 AND conversation_id = $2 AND sender_id = $3)
		`, *messageID, conversationID, peerID).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return ErrInvalidReport
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO chat_reports (conversation_id, reporter_id, target_user_id, message_id, reason)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING
	`, conversationID, reporterID, peerID, messageID, reason)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
