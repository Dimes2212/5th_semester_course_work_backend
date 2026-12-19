ALTER TABLE chat_reports
    DROP CONSTRAINT chat_reports_moderator_id_fkey,
    DROP CONSTRAINT chat_reports_resolution_check,
    ADD CONSTRAINT chat_reports_moderator_id_fkey
        FOREIGN KEY (moderator_id) REFERENCES users (id),
    -- Keep decisions whose moderator was already purged.
    ADD CONSTRAINT chat_reports_check1 CHECK (
        (resolved_at IS NULL AND moderator_id IS NULL AND action IS NULL)
        OR (resolved_at IS NOT NULL AND moderator_id IS NOT NULL AND action IS NOT NULL)
    ) NOT VALID;

DROP INDEX chat_reports_moderator_idx;
DROP INDEX users_deleted_at_idx;
