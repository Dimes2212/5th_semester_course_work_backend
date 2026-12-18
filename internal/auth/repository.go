package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/Dimes2212/5th_semester_course_work_backend/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) FindUserByEmail(ctx context.Context, email string) (user.User, error) {
	var foundUser user.User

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
		WHERE email = $1
		  AND deleted_at IS NULL
	`, email).Scan(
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

func (r *Repository) IsUserActive(ctx context.Context, userID string) (bool, error) {
	var active bool

	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM users
			WHERE id = $1
			  AND deleted_at IS NULL
			  AND blocked_at IS NULL
		)
	`, userID).Scan(&active)

	return active, err
}

func (r *Repository) CreateUser(ctx context.Context, fullName, email, passwordHash, consentVersion string) (user.User, error) {
	var newUser user.User

	err := r.db.QueryRow(ctx, `
		WITH created_user AS (
			INSERT INTO users (full_name, email, password_hash)
			VALUES ($1, $2, $3)
			RETURNING id, full_name, email, password_hash, role, avatar_key,
			          created_at, updated_at, deleted_at, blocked_at
		), recorded_consent AS (
			INSERT INTO user_consents (user_id, consent_version)
			SELECT id, $4 FROM created_user
			RETURNING user_id
		)
		SELECT id, full_name, email, password_hash, role, avatar_key,
		       created_at, updated_at, deleted_at, blocked_at
		FROM created_user JOIN recorded_consent ON user_id = id
	`, fullName, email, passwordHash, consentVersion).Scan(
		&newUser.ID,
		&newUser.FullName,
		&newUser.Email,
		&newUser.PasswordHash,
		&newUser.Role,
		&newUser.AvatarKey,
		&newUser.CreatedAt,
		&newUser.UpdatedAt,
		&newUser.DeletedAt,
		&newUser.BlockedAt,
	)

	return newUser, err
}

func (r *Repository) CreateRefreshSession(ctx context.Context, session RefreshSession) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO refresh_sessions (user_id, token_hash, device_name, expires_at)
		VALUES ($1, $2, $3, $4)
	`, session.UserID, session.TokenHash, session.DeviceName, session.ExpiresAt)

	return err
}

func (r *Repository) RotateRefreshSession(
	ctx context.Context,
	oldTokenHash string,
	newTokenHash string,
	expiresAt time.Time,
) (user.User, error) {
	var foundUser user.User

	err := r.db.QueryRow(ctx, `
		WITH revoked_session AS (
			UPDATE refresh_sessions AS session
			SET revoked_at = now()
			FROM users
			WHERE session.token_hash = $1
			  AND session.revoked_at IS NULL
			  AND session.expires_at > now()
			  AND users.id = session.user_id
			  AND users.deleted_at IS NULL
			  AND users.blocked_at IS NULL
			RETURNING session.user_id, session.device_name
		),
		created_session AS (
			INSERT INTO refresh_sessions (user_id, token_hash, device_name, expires_at)
			SELECT user_id, $2, device_name, $3
			FROM revoked_session
			RETURNING user_id
		)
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
		WHERE id = (
			SELECT user_id
			FROM created_session
		)
	`, oldTokenHash, newTokenHash, expiresAt).Scan(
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

func (r *Repository) RevokeRefreshSession(ctx context.Context, tokenHash string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE refresh_sessions
		SET revoked_at = now()
		WHERE token_hash = $1
		  AND revoked_at IS NULL
	`, tokenHash)

	return err
}

func (r *Repository) DeleteExpiredSessions(ctx context.Context) (int64, error) {
	commandTag, err := r.db.Exec(ctx, `
		DELETE FROM refresh_sessions
		WHERE expires_at < now() - interval '7 days'
		   OR revoked_at < now() - interval '7 days'
	`)

	if err != nil {
		return 0, fmt.Errorf(
			"delete expired refresh sessions: %w",
			err,
		)
	}
	return commandTag.RowsAffected(), nil
}
