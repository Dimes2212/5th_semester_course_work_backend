package user

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{
		db: db,
	}
}

func (r *Repository) FindByID(ctx context.Context, userID string) (User, error) {
	var foundUser User

	err := r.db.QueryRow(ctx, `
		SELECT
			id,
			full_name,
			email,
			password_hash,
			role,
			avatar_key,
			created_at,
			updated_at,
			deleted_at,
			blocked_at
		FROM users
		WHERE id = $1
		  AND deleted_at IS NULL
	`, userID).Scan(
		&foundUser.ID,
		&foundUser.FullName,
		&foundUser.Email,
		&foundUser.PasswordHash,
		&foundUser.Role,
		&foundUser.AvatarKey,
		&foundUser.CreatedAt,
		&foundUser.UpdatedAt,
		&foundUser.DeletedAt,
		&foundUser.BlockedAt,
	)

	return foundUser, err
}

func (r *Repository) UpdateFullName(ctx context.Context, userID string, fullName string) (User, error) {
	var updatedUser User

	err := r.db.QueryRow(ctx, `
		UPDATE users
		SET full_name = $1,
			updated_at = now()
		WHERE id = $2 AND deleted_at IS NULL
		RETURNING
			id,
			full_name,
			email,
			password_hash,
			role,
			avatar_key,
			created_at,
			updated_at,
			deleted_at,
			blocked_at;
	`, fullName, userID).Scan(
		&updatedUser.ID,
		&updatedUser.FullName,
		&updatedUser.Email,
		&updatedUser.PasswordHash,
		&updatedUser.Role,
		&updatedUser.AvatarKey,
		&updatedUser.CreatedAt,
		&updatedUser.UpdatedAt,
		&updatedUser.DeletedAt,
		&updatedUser.BlockedAt,
	)

	return updatedUser, err
}

func (r *Repository) DeleteByID(ctx context.Context, userID string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	result, err := tx.Exec(ctx, `
		UPDATE users
		SET deleted_at = now(),
		    updated_at = now()
		WHERE id = $1
		  AND deleted_at IS NULL
	`, userID)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}

	_, err = tx.Exec(ctx, `
		UPDATE listings
		SET deleted_at = now(),
		    updated_at = now()
		WHERE author_id = $1
		  AND deleted_at IS NULL
	`, userID)
	if err != nil {
		return fmt.Errorf("hide deleted user's listings: %w", err)
	}

	// Messages are deleted by the conversations foreign key.
	_, err = tx.Exec(ctx, `
		DELETE FROM conversations
		WHERE initiator_id = $1
		   OR listing_id IN (SELECT id FROM listings WHERE author_id = $1)
	`, userID)
	if err != nil {
		return fmt.Errorf("delete user's conversations: %w", err)
	}

	_, err = tx.Exec(ctx, "DELETE FROM user_blocks WHERE blocker_id = $1 OR blocked_user_id = $1", userID)
	if err != nil {
		return fmt.Errorf("delete user's personal blocks: %w", err)
	}

	_, err = tx.Exec(ctx, `
		UPDATE refresh_sessions
		SET revoked_at = now()
		WHERE user_id = $1
		  AND revoked_at IS NULL
	`, userID)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}
