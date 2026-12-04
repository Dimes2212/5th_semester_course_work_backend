WITH disabled_admin AS (
    UPDATE users
    SET password_hash = 'disabled-by-migration-000006',
        blocked_at = COALESCE(blocked_at, now()),
        updated_at = now()
    WHERE lower(email) = 'raduloffd@gmail.com'
      AND role = 'admin'
    RETURNING id
)
UPDATE refresh_sessions
SET revoked_at = now()
WHERE user_id IN (SELECT id FROM disabled_admin)
  AND revoked_at IS NULL;
