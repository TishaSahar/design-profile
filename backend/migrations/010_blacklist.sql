-- Contacts whose owners may not submit project requests any more. The admin adds
-- the e-mail and phone of a request from the admin panel. Values are stored
-- normalized (see internal/service/blacklist.go), so spelling does not matter.
-- Migrations run on every startup, so everything here must be idempotent.
CREATE TABLE IF NOT EXISTS blacklist (
    kind       VARCHAR(16)  NOT NULL CHECK (kind IN ('email', 'phone')),
    value      VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (kind, value)
);
