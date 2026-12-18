package admin

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

const removedMessageText = "Сообщение удалено модератором"

func (r *Repository) FindReports(ctx context.Context) ([]ModerationReport, error) {
	rows, err := r.db.Query(ctx, `
		SELECT report.id, CASE WHEN report.message_id IS NULL THEN 'user' ELSE 'message' END,
		       report.reason, message.text, report.target_user_id, target.full_name
		FROM chat_reports AS report
		JOIN users AS target ON target.id = report.target_user_id
		LEFT JOIN messages AS message ON message.id = report.message_id
		WHERE report.resolved_at IS NULL
		ORDER BY report.created_at, report.id
		LIMIT 50
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	reports := make([]ModerationReport, 0)
	for rows.Next() {
		var report ModerationReport
		if err := rows.Scan(&report.ID, &report.Kind, &report.Reason, &report.Excerpt, &report.TargetUserID, &report.TargetUserName); err != nil {
			return nil, err
		}
		reports = append(reports, report)
	}
	return reports, rows.Err()
}

func (r *Repository) ResolveReport(ctx context.Context, reportID, moderatorID string, action ReportAction) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var conversationID, targetID string
	err = tx.QueryRow(ctx, "SELECT conversation_id, target_user_id FROM chat_reports WHERE id = $1", reportID).
		Scan(&conversationID, &targetID)
	if err != nil {
		return err
	}
	// Match account deletion's lock order before locking the report it can cascade-delete.
	if action == BlockReportedUser {
		if err := tx.QueryRow(ctx, "SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE", targetID).Scan(&targetID); err != nil {
			return err
		}
	}
	if err := tx.QueryRow(ctx, "SELECT id FROM conversations WHERE id = $1 FOR KEY SHARE", conversationID).Scan(&conversationID); err != nil {
		return err
	}

	var messageID *string
	var resolved bool
	err = tx.QueryRow(ctx, "SELECT message_id, resolved_at IS NOT NULL FROM chat_reports WHERE id = $1 FOR UPDATE", reportID).
		Scan(&messageID, &resolved)
	if err != nil {
		return err
	}
	if resolved {
		return ErrReportAlreadyResolved
	}

	switch action {
	case RemoveReportedMessage:
		if messageID == nil {
			return ErrInvalidReportAction
		}
		_, err = tx.Exec(ctx, "UPDATE messages SET text = $2 WHERE id = $1", *messageID, removedMessageText)
		if err != nil {
			return err
		}
	case BlockReportedUser:
		_, err := setUserBlocked(ctx, tx, targetID, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidReportAction
		}
		if err != nil {
			return err
		}
	}

	_, err = tx.Exec(ctx, `
		UPDATE chat_reports SET moderator_id = $2, action = $3, resolved_at = now()
		WHERE id = $1
	`, reportID, moderatorID, action)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
