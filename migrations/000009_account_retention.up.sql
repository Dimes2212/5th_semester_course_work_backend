CREATE INDEX users_deleted_at_idx ON users (deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX chat_reports_moderator_idx ON chat_reports (moderator_id) WHERE moderator_id IS NOT NULL;

ALTER TABLE chat_reports
    DROP CONSTRAINT chat_reports_moderator_id_fkey,
    DROP CONSTRAINT chat_reports_check1,
    ADD CONSTRAINT chat_reports_moderator_id_fkey
        FOREIGN KEY (moderator_id) REFERENCES users (id) ON DELETE SET NULL,
    ADD CONSTRAINT chat_reports_resolution_check CHECK (
        (resolved_at IS NULL AND moderator_id IS NULL AND action IS NULL)
        OR (resolved_at IS NOT NULL AND action IS NOT NULL)
    );
