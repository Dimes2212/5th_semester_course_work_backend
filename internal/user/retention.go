package user

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	accountCleanupInterval = time.Hour
	accountPurgeTimeout    = 2 * time.Minute
)

type AccountPhotoStorage interface {
	PurgeObjectVersions(ctx context.Context, key string, matchPrefix bool) error
}

func RunDeletedAccountCleanup(ctx context.Context, repository *Repository, storage AccountPhotoStorage) {
	ticker := time.NewTicker(accountCleanupInterval)
	defer ticker.Stop()

	for {
		repository.purgeExpiredAccounts(ctx, storage)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (r *Repository) purgeExpiredAccounts(ctx context.Context, storage AccountPhotoStorage) {
	readCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	rows, err := r.db.Query(readCtx, `
		SELECT id FROM users
		WHERE deleted_at IS NOT NULL
		  AND deleted_at + interval '1 year' <= now()
		ORDER BY deleted_at, id
	`)
	var userIDs []string
	if err == nil {
		userIDs, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("account retention: list expired accounts: %v", err)
		}
		return
	}

	for _, userID := range userIDs {
		if ctx.Err() != nil {
			return
		}
		purgeCtx, cancel := context.WithTimeout(ctx, accountPurgeTimeout)
		err := r.purgeAccount(purgeCtx, storage, userID)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("account retention: cleanup failed and will be retried: %v", err)
		}
	}
}

type accountPhotoTarget struct {
	key         string
	matchPrefix bool
}

func (r *Repository) purgeAccount(ctx context.Context, storage AccountPhotoStorage, userID string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var lockedID string
	err = tx.QueryRow(ctx, `
		SELECT id FROM users
		WHERE id = $1 AND deleted_at + interval '1 year' <= now()
		FOR UPDATE SKIP LOCKED
	`, userID).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `
		-- An entire listing prefix also covers versions of photos removed before this cleanup.
		SELECT 'listings/' || id::text || '/', TRUE FROM listings WHERE author_id = $1
		UNION
		SELECT avatar_key, FALSE FROM users AS owner
		WHERE owner.id = $1 AND btrim(avatar_key) <> ''
		  AND NOT EXISTS (SELECT 1 FROM users WHERE id <> $1 AND avatar_key = owner.avatar_key)
		  AND NOT EXISTS (
		      SELECT 1 FROM listing_photos AS photo JOIN listings ON listings.id = photo.listing_id
		      WHERE listings.author_id <> $1 AND photo.storage_key = owner.avatar_key
		  )
		UNION
		SELECT photo.storage_key, FALSE
		FROM listing_photos AS photo JOIN listings AS listing ON listing.id = photo.listing_id
		WHERE listing.author_id = $1
		  AND NOT starts_with(photo.storage_key, 'listings/' || listing.id::text || '/')
		  AND NOT EXISTS (SELECT 1 FROM users WHERE id <> $1 AND avatar_key = photo.storage_key)
		  AND NOT EXISTS (
		      SELECT 1 FROM listing_photos AS other JOIN listings ON listings.id = other.listing_id
		      WHERE listings.author_id <> $1 AND other.storage_key = photo.storage_key
		  )
	`, lockedID)
	if err != nil {
		return err
	}
	targets, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (accountPhotoTarget, error) {
		var target accountPhotoTarget
		err := row.Scan(&target.key, &target.matchPrefix)
		return target, err
	})
	if err != nil {
		return err
	}

	// Older soft deletions may have left dialogues started on other people's listings.
	if _, err := tx.Exec(ctx, "DELETE FROM conversations WHERE initiator_id = $1", lockedID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM messages WHERE sender_id = $1", lockedID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM listings WHERE author_id = $1", lockedID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM users WHERE id = $1", lockedID); err != nil {
		return err
	}

	for _, target := range targets {
		if err := storage.PurgeObjectVersions(ctx, target.key, target.matchPrefix); err != nil {
			return fmt.Errorf("purge account photos: %w", err)
		}
	}
	return tx.Commit(ctx)
}
