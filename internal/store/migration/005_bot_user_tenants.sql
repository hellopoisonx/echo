CREATE TABLE IF NOT EXISTS bot_user_tenants (
    sender_id   TEXT NOT NULL,
    tenant_id   BIGINT NOT NULL,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    PRIMARY KEY (sender_id)
);
