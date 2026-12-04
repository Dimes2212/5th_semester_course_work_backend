package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func provisionAdmin(ctx context.Context, db *pgxpool.Pool, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: campuslost admin-set EMAIL (password via stdin)")
	}
	email := strings.ToLower(strings.TrimSpace(args[0]))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 255 {
		return errors.New("invalid administrator email")
	}

	reader := bufio.NewScanner(os.Stdin)
	if !reader.Scan() {
		return errors.New("supply the administrator password via stdin")
	}
	password := reader.Text()
	if len(password) < 24 || len(password) > 72 || !validProductionSecret(password, 24) {
		return errors.New("use a unique administrator password of 24 to 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return errors.New("could not hash administrator password")
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var id string
	err = db.QueryRow(ctx, `
		WITH administrator AS (
			INSERT INTO users (full_name, email, password_hash, role)
			VALUES ('Administrator', $1, $2, 'admin')
			ON CONFLICT (lower(email)) DO UPDATE
			SET password_hash = EXCLUDED.password_hash, blocked_at = NULL, updated_at = now()
			WHERE users.role = 'admin' AND users.deleted_at IS NULL
			RETURNING id
		), revoked_sessions AS (
			UPDATE refresh_sessions
			SET revoked_at = now()
			WHERE user_id IN (SELECT id FROM administrator)
			  AND revoked_at IS NULL
		)
		SELECT id FROM administrator
	`, email, string(hash)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errors.New("email belongs to a regular or deleted account")
	}
	if err != nil {
		return errors.New("could not provision administrator; check that migrations are applied")
	}

	fmt.Println("Administrator configured. Previous refresh sessions revoked.")
	return nil
}
