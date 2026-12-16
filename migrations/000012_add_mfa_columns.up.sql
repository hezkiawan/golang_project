ALTER TABLE users
ADD COLUMN mfa_secret_enc TEXT,
ADD COLUMN mfa_enabled BOOLEAN NOT NULL DEFAULT false,
-- TOTP time step that was most recently accepted for that user
ADD COLUMN mfa_last_used_step BIGINT;