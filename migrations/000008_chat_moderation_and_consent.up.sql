CREATE TABLE user_blocks (
    blocker_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    blocked_user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (blocker_id, blocked_user_id),
    CHECK (blocker_id <> blocked_user_id)
);

CREATE INDEX user_blocks_blocked_user_idx ON user_blocks (blocked_user_id);

CREATE TABLE chat_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    reporter_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    target_user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    message_id UUID REFERENCES messages (id) ON DELETE CASCADE,
    reason TEXT NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    moderator_id UUID REFERENCES users (id),
    action TEXT CHECK (action IN ('dismiss', 'remove_message', 'block_user')),
    resolved_at TIMESTAMPTZ,
    CHECK (reporter_id <> target_user_id),
    CHECK (
        (resolved_at IS NULL AND moderator_id IS NULL AND action IS NULL)
        OR (resolved_at IS NOT NULL AND moderator_id IS NOT NULL AND action IS NOT NULL)
    )
);

CREATE UNIQUE INDEX chat_reports_open_target_idx
    ON chat_reports (conversation_id, reporter_id, target_user_id, message_id)
    NULLS NOT DISTINCT WHERE resolved_at IS NULL;

CREATE INDEX chat_reports_open_queue_idx ON chat_reports (created_at, id) WHERE resolved_at IS NULL;
CREATE INDEX chat_reports_conversation_idx ON chat_reports (conversation_id);
CREATE INDEX chat_reports_message_idx ON chat_reports (message_id) WHERE message_id IS NOT NULL;

CREATE TABLE user_consents (
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    consent_version TEXT NOT NULL CHECK (btrim(consent_version) <> ''),
    accepted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, consent_version)
);
