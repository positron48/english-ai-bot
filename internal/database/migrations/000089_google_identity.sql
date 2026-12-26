-- Keep users.id as the owner of all progress, subscriptions and permissions.
-- The existing UNIQUE constraint still covers every linked Telegram account.
ALTER TABLE users
    ALTER COLUMN telegram_id DROP NOT NULL,
    ADD COLUMN google_sub TEXT UNIQUE,
    ADD COLUMN google_email TEXT,
    ADD CONSTRAINT users_login_method CHECK (telegram_id IS NOT NULL OR google_sub IS NOT NULL),
    ADD CONSTRAINT users_google_sub_nonempty CHECK (btrim(google_sub) <> '');

COMMENT ON COLUMN users.google_sub IS 'Verified Google subject. Email is display metadata only.';
